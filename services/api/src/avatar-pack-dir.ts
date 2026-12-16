import { readdir, readFile, stat } from 'node:fs/promises'
import { join } from 'node:path'
import { PACK_LIMITS, type PackSummary, parseManifest } from './avatar-manifest.js'
import type { SchemaChecker } from './avatar-schema.js'

const idPattern = /^[a-z][a-z0-9_]{1,31}$/
const pngSignature = Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a])
export const MAX_PREVIEW_BYTES = 256 << 10

/** True when `bytes` starts with the PNG signature: previews are served as images only if they are PNGs. */
export function isPng(bytes: Buffer): boolean { return bytes.subarray(0, 8).equals(pngSignature) }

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

  /** The preview image of a pack, or null (no preview, too large, not a PNG). */
  async preview(summary: PackSummary): Promise<Buffer | null> {
    if (!summary.preview) return null
    try {
      const path = join(this.directory, summary.id, summary.preview)
      if ((await stat(path)).size > MAX_PREVIEW_BYTES) return null
      const bytes = await readFile(path)
      return isPng(bytes) ? bytes : null
    } catch { return null }
  }
}
