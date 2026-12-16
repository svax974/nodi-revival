import { createHash } from 'node:crypto'
import { AvatarError } from './avatar-errors.js'
import { type CatalogClient, type CatalogIndex, type IndexEntry, type TrustedKey, verifyIndex } from './avatar-catalog.js'
import { installPack, removePack } from './avatar-install.js'
import { type PackSummary, validatePack } from './avatar-manifest.js'
import { isPng, MAX_PREVIEW_BYTES, PackDirectory } from './avatar-pack-dir.js'
import type { SchemaChecker } from './avatar-schema.js'
import { compareVersions } from './avatar-semver.js'
import { StateFiles } from './avatar-state.js'
import { readArchive } from './avatar-zip.js'

export type PackStatus = 'bundled' | 'installed' | 'updateAvailable' | 'notInstalled' | 'unsupported'

export interface AvatarPackView {
  id: string
  name: string
  description: string
  kind: string
  status: PackStatus
  /** Version of the pack the box would show (installed or bundled), else the catalogue's. */
  version: string
  installedVersion: string | null
  bundledVersion: string | null
  catalogVersion: string | null
  installable: boolean
  removable: boolean
  selectable: boolean
  active: boolean
  hasPreview: boolean
  unsupportedReason?: 'procedural' | 'kind'
}

export interface AvatarsView {
  active: string
  packs: AvatarPackView[]
  catalogue: { lastCheckAt: string | null; sequence: number | null; error: { code: string; message: string } | null }
}

export interface AvatarServiceOptions {
  directory: string
  bundledDirectory: string
  checker: SchemaChecker
  keys: readonly TrustedKey[]
  client: CatalogClient
  log?: (message: string) => void
  now?: () => Date
}

/** Failures that make the catalogue itself untrustworthy: nothing is listed from it until a good check. */
const refusals = new Set(['signature', 'unknown-key', 'rollback', 'schema', 'malformed'])

/**
 * Orchestrates the avatar catalogue for the control API: lists bundled,
 * installed and catalogue packs, checks the signed index, installs and removes
 * packs. Rules: docs/AVATAR_CATALOG.md sections 4 to 6. One mutation at a time.
 */
export class AvatarService {
  private index: CatalogIndex | null = null
  private loaded = false
  private lastError: { code: string; message: string } | null = null
  private busy = false
  private readonly installed: PackDirectory
  private readonly bundled: PackDirectory
  private readonly state: StateFiles
  private readonly log: (message: string) => void

  constructor(private readonly options: AvatarServiceOptions) {
    this.log = options.log ?? (() => {})
    this.installed = new PackDirectory(options.directory, options.checker, this.log)
    this.bundled = new PackDirectory(options.bundledDirectory, options.checker, this.log)
    this.state = new StateFiles(options.directory)
  }

  private async exclusive<T>(action: () => Promise<T>): Promise<T> {
    if (this.busy) throw new AvatarError('busy')
    this.busy = true
    try { return await action() } finally { this.busy = false }
  }

  private readonly previews = new Map<string, Buffer>()

  private async cachedIndex(): Promise<CatalogIndex | null> {
    if (!this.loaded) {
      this.loaded = true
      const cached = await this.state.loadIndex()
      if (cached) {
        try { this.index = verifyIndex(cached.bytes, cached.signature, this.options.keys) } catch { this.index = null }
      }
    }
    return this.index
  }

  /** The pack shown for an id when both a bundled and an installed copy exist: the higher version, bundled on a tie. */
  private effective(bundled: PackSummary | undefined, installed: PackSummary | undefined): PackSummary | undefined {
    if (bundled && installed) return compareVersions(installed.version, bundled.version) > 0 ? installed : bundled
    return bundled ?? installed
  }

  private async packs(): Promise<{ bundled: Map<string, PackSummary>; installed: Map<string, PackSummary> }> {
    const toMap = (list: PackSummary[]) => new Map(list.map((pack) => [pack.id, pack]))
    return { bundled: toMap(await this.bundled.list()), installed: toMap(await this.installed.list()) }
  }

  /** Ids the owner may choose for the LCD: renderable packs, bundled or installed. */
  async selectableIds(): Promise<string[]> {
    const { bundled, installed } = await this.packs()
    return [...new Set([...bundled.keys(), ...installed.keys()])]
      .filter((id) => this.effective(bundled.get(id), installed.get(id))?.kind === 'vector')
  }

  async view(active: string): Promise<AvatarsView> {
    const index = await this.cachedIndex()
    const { bundled, installed } = await this.packs()
    const entries = new Map((index?.packs ?? []).map((entry) => [entry.id, entry]))
    const ids = [...new Set([...bundled.keys(), ...installed.keys(), ...entries.keys()])]
    const packs = ids.map((id) => this.describe(id, bundled.get(id), installed.get(id), entries.get(id), active))
    packs.sort((a, b) => Number(b.bundledVersion !== null) - Number(a.bundledVersion !== null) || a.name.localeCompare(b.name))
    const state = await this.state.read()
    return { active, packs, catalogue: { lastCheckAt: state.lastCheckAt, sequence: index?.sequence ?? null, error: this.lastError } }
  }

  private describe(id: string, bundled: PackSummary | undefined, installed: PackSummary | undefined, entry: IndexEntry | undefined, active: string): AvatarPackView {
    const local = this.effective(bundled, installed)
    const source = local ?? entry!
    const newer = entry?.kind === 'vector' && (!local || compareVersions(entry.version, local.version) > 0)
    let status: PackStatus
    let unsupportedReason: AvatarPackView['unsupportedReason']
    if (local ? local.kind !== 'vector' : entry!.kind !== 'vector') {
      status = 'unsupported'
      unsupportedReason = source.kind === 'procedural' ? 'procedural' : 'kind'
    } else if (newer) status = local ? 'updateAvailable' : 'notInstalled'
    else status = local === bundled ? 'bundled' : 'installed'
    return {
      id, name: source.name, description: source.description, kind: source.kind, status, version: source.version,
      installedVersion: installed?.version ?? null, bundledVersion: bundled?.version ?? null, catalogVersion: entry?.version ?? null,
      installable: status === 'notInstalled' || status === 'updateAvailable',
      removable: installed !== undefined, selectable: local?.kind === 'vector', active: id === active,
      hasPreview: Boolean(local?.preview ?? entry?.previewFile),
      ...(unsupportedReason ? { unsupportedReason } : {}),
    }
  }

  private async refreshIndex(): Promise<CatalogIndex> {
    try {
      const { bytes, signature } = await this.options.client.fetchIndex()
      const index = verifyIndex(bytes, signature, this.options.keys)
      const state = await this.state.read()
      if (index.sequence < state.highestSequence) throw new AvatarError('rollback', `${index.sequence} < ${state.highestSequence}`)
      await this.state.write({ highestSequence: Math.max(index.sequence, state.highestSequence), lastCheckAt: (this.options.now?.() ?? new Date()).toISOString() })
      await this.state.saveIndex(bytes, signature)
      this.index = index
      this.loaded = true
      this.lastError = null
      this.log(`avatar catalogue accepted: sequence ${index.sequence}, ${index.packs.length} packs`)
      return index
    } catch (error) {
      const failure = error instanceof AvatarError ? error : new AvatarError('io', (error as NodeJS.ErrnoException).code ?? 'state write failed')
      this.lastError = { code: failure.code, message: failure.message }
      if (refusals.has(failure.code)) this.index = null
      this.loaded = true
      this.log(`avatar catalogue refused: ${failure.code}`)
      throw failure
    }
  }

  /** Fetches and verifies the catalogue index: an explicit user action (never automatic). */
  check(): Promise<CatalogIndex> { return this.exclusive(() => this.refreshIndex()) }

  /** Downloads, verifies and installs the catalogue's current version of pack `id`. */
  install(id: string): Promise<PackSummary> {
    return this.exclusive(async () => {
      const index = (await this.cachedIndex()) ?? await this.refreshIndex()
      const entry = index.packs.find((candidate) => candidate.id === id)
      if (!entry) throw new AvatarError('not-found', id)
      if (entry.kind !== 'vector') throw new AvatarError('unsupported', entry.kind)
      const { bundled, installed } = await this.packs()
      const floor = [bundled.get(id), installed.get(id)].filter((pack): pack is PackSummary => pack !== undefined).map((pack) => pack.version)
        .reduce<string | null>((best, version) => (best === null || compareVersions(version, best) > 0 ? version : best), null)
      if (floor !== null && compareVersions(entry.version, floor) <= 0) throw new AvatarError('not-newer', `${entry.version} <= ${floor}`)
      const archive = await this.options.client.fetchArchive(entry)
      if (archive.length !== entry.size || createHash('sha256').update(archive).digest('hex') !== entry.sha256) throw new AvatarError('checksum', id)
      const files = readArchive(archive)
      const summary = validatePack(new Map(files.map((file) => [file.name, file.data])), this.options.checker, { id: entry.id, version: entry.version })
      if (summary.kind !== 'vector') throw new AvatarError('unsupported', summary.kind)
      await installPack(this.options.directory, id, files)
      this.log(`avatar installed: ${id} ${summary.version}`)
      return summary
    }).catch((error: unknown) => {
      if (error instanceof AvatarError && error.code !== 'busy') this.log(`avatar install refused: ${id} ${error.code}`)
      throw error
    })
  }

  /** Deletes the installed copy of `id`; a bundled pack alone cannot be removed. */
  remove(id: string): Promise<void> {
    return this.exclusive(async () => {
      if (await removePack(this.options.directory, id)) { this.log(`avatar removed: ${id}`); return }
      if (await this.bundled.read(id)) throw new AvatarError('bundled', id)
      throw new AvatarError('not-found', id)
    })
  }

  /** PNG preview of `id`: the installed or bundled pack's own, else the catalogue's (size-capped). */
  async preview(id: string): Promise<Buffer | null> {
    const { bundled, installed } = await this.packs()
    const local = this.effective(bundled.get(id), installed.get(id))
    if (local) {
      const owner = local === installed.get(id) ? this.installed : this.bundled
      const bytes = await owner.preview(local)
      if (bytes) return bytes
    }
    const entry = (await this.cachedIndex())?.packs.find((candidate) => candidate.id === id)
    if (!entry?.previewFile) return null
    const key = `${entry.id}@${entry.version}:${entry.previewFile}`
    const memo = this.previews.get(key)
    if (memo) return memo
    try {
      const bytes = await this.options.client.fetchPreview(entry)
      if (bytes.length > MAX_PREVIEW_BYTES || !isPng(bytes)) return null
      if (this.previews.size >= 32) this.previews.clear()
      this.previews.set(key, bytes)
      return bytes
    } catch { return null }
  }
}
