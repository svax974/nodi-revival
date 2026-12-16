import { createPublicKey, type KeyObject, verify } from 'node:crypto'
import { readFileSync } from 'node:fs'
import { AvatarError } from './avatar-errors.js'
import { FETCH_LIMITS, fetchLimited } from './avatar-http.js'
import { isVersion } from './avatar-semver.js'

/** Client side of the signed avatar catalogue: docs/AVATAR_CATALOG.md sections 3 and 4. */
export interface TrustedKey { keyId: string; key: KeyObject }

export interface IndexEntry {
  id: string
  name: string
  version: string
  kind: string
  painter?: string
  description: string
  file: string
  size: number
  sha256: string
  /** The three preview fields are signed and come together, or none (docs/AVATAR_CATALOG.md section 3). */
  previewFile?: string
  previewSize?: number
  previewSha256?: string
}

export interface CatalogIndex { schemaVersion: 1; sequence: number; keyId: string; generatedAt: string; packs: IndexEntry[] }

const spkiPrefix = Buffer.from('302a300506032b6570032100', 'hex')
const idPattern = /^[a-z][a-z0-9_]{1,31}$/
const fileNamePattern = /^[A-Za-z0-9_][A-Za-z0-9_.-]{0,99}$/

/** Reads `trusted-keys.json` (a list, so a key can rotate with a software update). */
export function loadTrustedKeys(path: string): TrustedKey[] {
  const data = JSON.parse(readFileSync(path, 'utf8')) as { schemaVersion?: unknown; keys?: Array<{ keyId?: unknown; publicKey?: unknown }> }
  if (data.schemaVersion !== 1 || !Array.isArray(data.keys)) throw new Error('trusted-keys.json: unsupported shape')
  return data.keys.map(({ keyId, publicKey }) => {
    const raw = typeof publicKey === 'string' ? Buffer.from(publicKey, 'base64') : Buffer.alloc(0)
    if (typeof keyId !== 'string' || raw.length !== 32) throw new Error('trusted-keys.json: invalid key entry')
    return { keyId, key: createPublicKey({ key: Buffer.concat([spkiPrefix, raw]), format: 'der', type: 'spki' }) }
  })
}

function malformed(reason: string): never { throw new AvatarError('malformed', reason) }

/** previewFile, previewSize and previewSha256 are all present or all absent; a partial set refuses the entry (so the whole index). */
function checkPreviewFields(e: Record<string, unknown>, previewFile: string): { previewSize: number; previewSha256: string } | null {
  const { previewSize, previewSha256 } = e
  if (previewFile === '' && previewSize === undefined && previewSha256 === undefined) return null
  if (previewFile === '' || previewSize === undefined || previewSha256 === undefined) return malformed('pack preview fields are partial')
  if (typeof previewSize !== 'number' || !Number.isInteger(previewSize) || previewSize < 1 || previewSize > FETCH_LIMITS.previewBytes) return malformed('pack previewSize')
  if (typeof previewSha256 !== 'string' || !/^[0-9a-f]{64}$/.test(previewSha256)) return malformed('pack previewSha256')
  return { previewSize, previewSha256 }
}

function checkEntry(value: unknown): IndexEntry {
  if (typeof value !== 'object' || value === null) return malformed('pack entry')
  const e = value as Record<string, unknown>
  const text = (field: string, max: number, optional = false): string => {
    const item = e[field]
    if (optional && item === undefined) return ''
    if (typeof item !== 'string' || item.length > max || (!optional && item === '')) return malformed(`pack ${field}`)
    return item
  }
  const id = text('id', 32)
  if (!idPattern.test(id)) malformed('pack id')
  const kind = text('kind', 20)
  if (!/^[a-z]+$/.test(kind)) malformed('pack kind')
  const version = text('version', 20)
  if (!isVersion(version)) malformed('pack version')
  const file = text('file', 100)
  if (!fileNamePattern.test(file)) malformed('pack file')
  const size = e.size, sha256 = text('sha256', 64)
  if (typeof size !== 'number' || !Number.isInteger(size) || size < 1 || size > FETCH_LIMITS.archiveBytes) malformed('pack size')
  if (!/^[0-9a-f]{64}$/.test(sha256)) malformed('pack sha256')
  const previewFile = text('previewFile', 100, true), painter = text('painter', 32, true)
  if (previewFile !== '' && !fileNamePattern.test(previewFile)) malformed('pack previewFile')
  const preview = checkPreviewFields(e, previewFile)
  return {
    id, name: text('name', 40), version, kind, description: text('description', 300, true), file, size: size as number, sha256,
    ...(painter ? { painter } : {}), ...(preview ? { previewFile, ...preview } : {}),
  }
}

/**
 * Verifies the Ed25519 signature over the EXACT bytes of `index.json` with the
 * key its own `keyId` names, then validates the structure. Any failure refuses
 * the whole catalogue. The sequence rule (no rollback) is the caller's: it owns
 * the persisted state.
 */
export function verifyIndex(bytes: Buffer, signatureText: string, keys: readonly TrustedKey[]): CatalogIndex {
  let parsed: unknown
  try { parsed = JSON.parse(bytes.toString('utf8')) } catch { return malformed('index.json is not JSON') }
  if (typeof parsed !== 'object' || parsed === null || Array.isArray(parsed)) return malformed('index.json is not an object')
  const index = parsed as Record<string, unknown>
  if (typeof index.keyId !== 'string') return malformed('keyId')
  const trusted = keys.find((candidate) => candidate.keyId === index.keyId)
  if (!trusted) throw new AvatarError('unknown-key', index.keyId.slice(0, 40))
  const encoded = signatureText.trim()
  if (!/^[A-Za-z0-9+/]{86}==$/.test(encoded) || !verify(null, bytes, trusted.key, Buffer.from(encoded, 'base64'))) throw new AvatarError('signature')
  if (index.schemaVersion !== 1) throw new AvatarError('schema', `schemaVersion ${String(index.schemaVersion).slice(0, 10)}`)
  if (typeof index.sequence !== 'number' || !Number.isInteger(index.sequence) || index.sequence < 0) return malformed('sequence')
  if (typeof index.generatedAt !== 'string' || !Array.isArray(index.packs) || index.packs.length > 200) return malformed('index fields')
  const packs = index.packs.map(checkEntry)
  if (new Set(packs.map((pack) => pack.id)).size !== packs.length) malformed('duplicate pack id')
  return { schemaVersion: 1, sequence: index.sequence, keyId: index.keyId, generatedAt: index.generatedAt, packs }
}

export interface CatalogClientOptions { baseUrl: string; allowInsecure?: boolean; timeoutMs?: number; fetchImpl?: typeof fetch }

/** Downloads the catalogue files; verification is `verifyIndex` and the archive rules are `readArchive`. */
export class CatalogClient {
  constructor(private readonly options: CatalogClientOptions) {}

  private url(name: string): URL {
    let base: URL
    try { base = new URL(this.options.baseUrl) } catch { throw new AvatarError('insecure-url', 'invalid catalogue URL') }
    if (!base.pathname.endsWith('/')) base.pathname += '/'
    return new URL(name, base)
  }

  private get(name: string, maxBytes: number): Promise<Buffer> {
    const { allowInsecure, timeoutMs, fetchImpl } = this.options
    return fetchLimited(this.url(name), { maxBytes, allowInsecure, timeoutMs, fetchImpl })
  }

  async fetchIndex(): Promise<{ bytes: Buffer; signature: string }> {
    const bytes = await this.get('index.json', FETCH_LIMITS.indexBytes)
    const signature = (await this.get('index.json.sig', FETCH_LIMITS.signatureBytes)).toString('utf8')
    return { bytes, signature }
  }

  fetchArchive(entry: IndexEntry): Promise<Buffer> { return this.get(entry.file, FETCH_LIMITS.archiveBytes) }

  /** The preview, read at most as far as the SIGNED `previewSize` (enforced while streaming). The caller still checks the hash. */
  fetchPreview(entry: IndexEntry): Promise<Buffer> {
    if (!entry.previewFile || entry.previewSize === undefined) throw new AvatarError('not-found', 'no preview')
    return this.get(entry.previewFile, Math.min(entry.previewSize, FETCH_LIMITS.previewBytes))
  }
}
