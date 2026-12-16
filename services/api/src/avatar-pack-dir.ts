import { readdir, readFile, stat } from 'node:fs/promises'
import { join } from 'node:path'
import { PACK_LIMITS, type PackSummary, parseManifest } from './avatar-manifest.js'
import type { SchemaChecker } from './avatar-schema.js'

const idPattern = /^[a-z][a-z0-9_]{1,31}$/
const pngSignature = Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a])
export const MAX_PREVIEW_BYTES = 256 << 10

export const MAX_PREVIEW_SIDE = 2048

/** True when `bytes` starts with the PNG signature. */
export function isPng(bytes: Buffer): boolean { return bytes.subarray(0, 8).equals(pngSignature) }

/**
 * True when `bytes` is a PNG whose first chunk is a well-formed IHDR declaring
 * 1 to 2048 pixels on each side (read from the bytes, never from a header), at
 * most 256 KB: what the API serves as a preview. Nothing else is decoded here.
 */
export function isDisplayablePng(bytes: Buffer): boolean {
  if (bytes.length > MAX_PREVIEW_BYTES || bytes.length < 33 || !isPng(bytes)) return false
  if (bytes.readUInt32BE(8) !== 13 || bytes.subarray(12, 16).toString('latin1') !== 'IHDR') return false
  const width = bytes.readUInt32BE(16), height = bytes.readUInt32BE(20)
  return width >= 1 && width <= MAX_PREVIEW_SIDE && height >= 1 && height <= MAX_PREVIEW_SIDE
}

/**
 * A directory of packs, one sub-directory per id: the packs bundled with the box
 * (stamped copies of the screen agent's own) or the ones the catalogue installed.
 * Reading only; a pack whose manifest does not validate is skipped and reported
 * once through `warn`.
 */
export class PackDirectory {
  private readonly warned = new Set<string>()
  constructor(readonly directory: string, private readonly checker: SchemaChecker, private readonly warn: (message: string) => void = () => {}) {}

  async list(): Promise<PackSummary[]> {
    let names: string[]
    try { names = await readdir(this.directory) } catch { return [] }
    const found: PackSummary[] = []
    for (const name of names.filter((candidate) => idPattern.test(candidate)).sort()) {
      const summary = await this.read(name)
      if (summary) found.push(summary)
    }
    return found
  }

  async read(id: string): Promise<PackSummary | null> {
    if (!idPattern.test(id)) return null
    try {
      const path = join(this.directory, id, 'avatar.json')
      if ((await stat(path)).size > PACK_LIMITS.manifestBytes) throw new Error('avatar.json is too large')
      const { summary } = parseManifest(await readFile(path), this.checker)
      if (summary.id !== id) throw new Error(`manifest id ${summary.id} differs from its directory`)
      return summary
    } catch (error) {
      if ((error as NodeJS.ErrnoException).code === 'ENOENT') return null
      if (!this.warned.has(id)) { this.warned.add(id); this.warn(`avatar pack ${id} ignored: ${error instanceof Error ? error.message : 'unreadable'}`) }
      return null
    }
  }

  /** The preview image of a pack, or null (no preview, too large, not a PNG, dimensions out of range). */
  async preview(summary: PackSummary): Promise<Buffer | null> {
    if (!summary.preview) return null
    try {
      const path = join(this.directory, summary.id, summary.preview)
      if ((await stat(path)).size > MAX_PREVIEW_BYTES) return null
      const bytes = await readFile(path)
      return isDisplayablePng(bytes) ? bytes : null
    } catch { return null }
  }
}
