import { createHash, generateKeyPairSync, type KeyObject, sign } from 'node:crypto'
import { readdirSync, readFileSync, statSync } from 'node:fs'
import { createServer, type Server } from 'node:http'
import { dirname, join, relative, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { crc32, deflateRawSync } from 'node:zlib'
import type { IndexEntry, TrustedKey } from './avatar-catalog.js'

/** Helpers shared by the avatar tests: a ZIP writer that can also forge malicious archives, a signing key, a fake catalogue server. */
const here = dirname(fileURLToPath(import.meta.url))
export const repositoryRoot = resolve(here, '../../..')
export const engineRoot = resolve(repositoryRoot, 'hardware/screen-agent-go/avatar')
export const fixtureDirectory = resolve(here, '../test-fixtures/avatars')

export interface ZipSpec {
  name: string
  data?: Buffer | string
  method?: 0 | 8
  /** Size written in the headers instead of the real one (a lying header). */
  declaredSize?: number
  flags?: number
  unixMode?: number
  localName?: string
  crc?: number
}

function le(value: number, bytes: 2 | 4): Buffer {
  const out = Buffer.alloc(bytes)
  if (bytes === 2) out.writeUInt16LE(value); else out.writeUInt32LE(value >>> 0)
  return out
}

/** Builds a ZIP with a central directory; every header field a test may want to forge is a spec option. */
export function buildZip(specs: ZipSpec[], options: { trailing?: Buffer; entryCountOverride?: number } = {}): Buffer {
  const locals: Buffer[] = [], centrals: Buffer[] = []
  let offset = 0
  for (const spec of specs) {
    const raw = Buffer.from(spec.data ?? '')
    const method = spec.method ?? 8
    const body = method === 8 ? deflateRawSync(raw) : raw
    const crc = spec.crc ?? crc32(raw), size = spec.declaredSize ?? raw.length
    const name = Buffer.from(spec.name, 'latin1'), localName = Buffer.from(spec.localName ?? spec.name, 'latin1')
    const flags = spec.flags ?? 0
    const local = Buffer.concat([le(0x04034b50, 4), le(20, 2), le(flags, 2), le(method, 2), le(0, 2), le(33, 2), le(crc, 4), le(body.length, 4), le(size, 4), le(localName.length, 2), le(0, 2), localName, body])
    const attributes = ((spec.unixMode ?? 0o100644) << 16) >>> 0
    centrals.push(Buffer.concat([le(0x02014b50, 4), le((3 << 8) | 20, 2), le(20, 2), le(flags, 2), le(method, 2), le(0, 2), le(33, 2), le(crc, 4), le(body.length, 4), le(size, 4), le(name.length, 2), le(0, 2), le(0, 2), le(0, 2), le(0, 2), le(attributes, 4), le(offset, 4), name]))
    locals.push(local)
    offset += local.length
  }
  const directory = Buffer.concat(centrals)
  const count = options.entryCountOverride ?? specs.length
  const end = Buffer.concat([le(0x06054b50, 4), le(0, 2), le(0, 2), le(count, 2), le(count, 2), le(directory.length, 4), le(offset, 4), le(0, 2)])
  return Buffer.concat([...locals, directory, end, options.trailing ?? Buffer.alloc(0)])
}

/** Reads a directory tree into archive specs (names relative to it, `/` separated, sorted). */
export function specsFromDirectory(directory: string): ZipSpec[] {
  const found: ZipSpec[] = []
  const walk = (path: string): void => {
    for (const name of readdirSync(path).sort()) {
      const full = join(path, name)
      if (statSync(full).isDirectory()) walk(full)
      else found.push({ name: relative(directory, full).split('\\').join('/'), data: readFileSync(full) })
    }
  }
  walk(directory)
  return found
}

/** Specs of a valid vector pack: the bundled pole_position re-identified as `id` at `version`. */
export function vectorPackSpecs(id: string, version: string): ZipSpec[] {
  return specsFromDirectory(resolve(engineRoot, 'packs/pole_position')).map((spec) => {
    if (spec.name !== 'avatar.json') return spec
    const text = String(spec.data).replace('"id": "pole_position"', `"id": "${id}"`).replace('"version": "1.0.0"', `"version": "${version}"`)
    return { ...spec, data: text }
  })
}

/** A minimal PNG: signature, a well-formed IHDR declaring `width` x `height`, then `padding` filler bytes. Not decodable, which is all the API reads. */
export function pngBytes(width = 8, height = 8, padding = 0): Buffer {
  const header = Buffer.alloc(13)
  header.writeUInt32BE(width, 0); header.writeUInt32BE(height, 4); header.writeUInt8(8, 8); header.writeUInt8(6, 9)
  const type = Buffer.from('IHDR')
  const length = Buffer.alloc(4); length.writeUInt32BE(13)
  const crc = Buffer.alloc(4); crc.writeUInt32BE(crc32(Buffer.concat([type, header])))
  return Buffer.concat([Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]), length, type, header, crc, Buffer.alloc(padding, 1)])
}

/** An index entry whose three signed preview fields describe `png`. */
export function entryWithPreview(id: string, version: string, archive: Buffer, png: Buffer, previewFile = `${id}-${version}.png`): IndexEntry {
  return entryFor(id, version, archive, { previewFile, previewSize: png.length, previewSha256: sha256(png) })
}

export function sha256(bytes: Buffer): string { return createHash('sha256').update(bytes).digest('hex') }

export interface TestCatalogueKey { keyId: string; privateKey: KeyObject; trusted: TrustedKey }

export function newCatalogueKey(keyId = 'test-key'): TestCatalogueKey {
  const { privateKey, publicKey } = generateKeyPairSync('ed25519')
  return { keyId, privateKey, trusted: { keyId, key: publicKey } }
}

export function entryFor(id: string, version: string, archive: Buffer, extra: Partial<IndexEntry> = {}): IndexEntry {
  return { id, name: id, version, kind: 'vector', description: `${id} test pack`, file: `${id}-${version}.zip`, size: archive.length, sha256: sha256(archive), ...extra }
}

/** Serialises and signs an index with sorted keys, like the publisher. */
export function signedIndex(key: TestCatalogueKey, packs: IndexEntry[], overrides: Record<string, unknown> = {}): { bytes: Buffer; signature: string } {
  const index = { generatedAt: '2026-12-16T00:00:00Z', keyId: key.keyId, packs, schemaVersion: 1, sequence: 1, ...overrides }
  const bytes = Buffer.from(`${JSON.stringify(index, null, 2)}\n`)
  return { bytes, signature: `${sign(null, bytes, key.privateKey).toString('base64')}\n` }
}

export interface FakeCatalogue { url: string; origin: string; close: () => Promise<void>; files: Map<string, Buffer>; hits: string[]; redirects: Map<string, string> }

/** A catalogue server on 127.0.0.1 serving `files` (and 302s from `redirects`); closed by the caller. */
export async function startCatalogue(files: Record<string, Buffer> = {}): Promise<FakeCatalogue> {
  const state = { files: new Map(Object.entries(files)), hits: [] as string[], redirects: new Map<string, string>() }
  const server: Server = createServer((request, response) => {
    const path = new URL(request.url ?? '/', 'http://x').pathname.replace(/^\/catalogue\//, '')
    state.hits.push(path)
    const redirect = state.redirects.get(path)
    if (redirect) { response.writeHead(302, { location: redirect }); response.end(); return }
    const body = state.files.get(path)
    if (!body) { response.writeHead(404); response.end(); return }
    response.writeHead(200, { 'content-length': body.length })
    response.end(body)
  })
  await new Promise<void>((done) => server.listen(0, '127.0.0.1', done))
  const origin = `http://127.0.0.1:${(server.address() as { port: number }).port}`
  return { ...state, url: `${origin}/catalogue/`, origin, close: () => new Promise((done) => { server.closeAllConnections(); server.close(() => done()) }) }
}
