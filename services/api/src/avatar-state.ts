import { randomBytes } from 'node:crypto'
import { mkdir, readFile, rename, writeFile } from 'node:fs/promises'
import { join } from 'node:path'

/**
 * Small state files kept next to the installed packs (dot-files, so they never
 * look like a pack to the screen agent): the highest catalogue sequence ever
 * seen (rollback protection), the time of the last successful check and the last
 * verified index, so the list survives a restart without a new download. The
 * cached index is verified again when loaded; the file is not trusted.
 */
export interface CatalogState { highestSequence: number; lastCheckAt: string | null }

const stateFile = '.catalog-state.json'
const indexFile = '.catalog-index.json'
const signatureFile = '.catalog-index.json.sig'

async function writeAtomic(path: string, data: string | Buffer): Promise<void> {
  const temporary = `${path}.${randomBytes(6).toString('hex')}.tmp`
  await writeFile(temporary, data, { mode: 0o600 })
  await rename(temporary, path)
}

export class StateFiles {
  constructor(private readonly directory: string) {}

  async read(): Promise<CatalogState> {
    try {
      const data = JSON.parse(await readFile(join(this.directory, stateFile), 'utf8')) as Partial<CatalogState>
      const sequence = Number.isInteger(data.highestSequence) && (data.highestSequence as number) >= 0 ? data.highestSequence as number : 0
      return { highestSequence: sequence, lastCheckAt: typeof data.lastCheckAt === 'string' ? data.lastCheckAt : null }
    } catch {
      return { highestSequence: 0, lastCheckAt: null }
    }
  }

  async write(state: CatalogState): Promise<void> {
    await mkdir(this.directory, { recursive: true, mode: 0o755 })
    await writeAtomic(join(this.directory, stateFile), `${JSON.stringify(state)}\n`)
  }

  async saveIndex(bytes: Buffer, signature: string): Promise<void> {
    await writeAtomic(join(this.directory, indexFile), bytes)
    await writeAtomic(join(this.directory, signatureFile), signature)
  }

  async loadIndex(): Promise<{ bytes: Buffer; signature: string } | null> {
    try {
      return { bytes: await readFile(join(this.directory, indexFile)), signature: await readFile(join(this.directory, signatureFile), 'utf8') }
    } catch { return null }
  }
}
