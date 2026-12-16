import { randomBytes } from 'node:crypto'
import { chmod, mkdir, mkdtemp, readdir, rename, rm, stat, writeFile } from 'node:fs/promises'
import { dirname, join, resolve, sep } from 'node:path'
import { AvatarError } from './avatar-errors.js'
import type { ZipFile } from './avatar-zip.js'

/**
 * Writes and removes installed packs. The screen agent runs as another Unix user
 * and only reads this directory, so directories are 0755 and files 0644
 * whatever the umask. A pack is extracted into a temporary directory inside the
 * packs directory (same filesystem, so the final rename is atomic) and only then
 * moved into place; the previous version stays until the new one is there.
 */
const staleAfterMs = 10 * 60 * 1000

/** Resolves an archive entry name under `root`, refusing anything that would land outside it (zip-slip). */
export function safeTarget(root: string, name: string): string {
  const base = resolve(root)
  const target = resolve(base, name)
  if (!target.startsWith(base + sep)) throw new AvatarError('archive', `entry ${name} escapes the extraction directory`)
  return target
}

async function extract(files: readonly ZipFile[], root: string): Promise<void> {
  await chmod(root, 0o755)
  const directories = new Set<string>()
  for (const file of files) {
    const target = safeTarget(root, file.name)
    for (let dir = dirname(target); dir !== root && !directories.has(dir); dir = dirname(dir)) directories.add(dir)
    await mkdir(dirname(target), { recursive: true, mode: 0o755 })
    await writeFile(target, file.data, { flag: 'wx', mode: 0o644 })
    await chmod(target, 0o644)
  }
  for (const dir of directories) await chmod(dir, 0o755)
}

/** Removes leftovers of an interrupted install (temporary and replaced directories). */
export async function cleanStale(directory: string): Promise<void> {
  let names: string[]
  try { names = await readdir(directory) } catch { return }
  for (const name of names.filter((candidate) => candidate.startsWith('.tmp-') || candidate.startsWith('.old-'))) {
    const path = join(directory, name)
    try { if (Date.now() - (await stat(path)).mtimeMs > staleAfterMs) await rm(path, { recursive: true, force: true }) } catch { /* best effort */ }
  }
}

/** Installs the validated files of pack `id` as `<directory>/<id>/`, replacing a previous copy atomically. */
export async function installPack(directory: string, id: string, files: readonly ZipFile[]): Promise<void> {
  await mkdir(directory, { recursive: true, mode: 0o755 })
  await cleanStale(directory)
  const staging = await mkdtemp(join(directory, '.tmp-'))
  const previous = join(directory, `.old-${randomBytes(6).toString('hex')}`)
  const target = join(directory, id)
  let moved = false
  try {
    await extract(files, staging)
    try { await rename(target, previous); moved = true } catch (error) { if ((error as NodeJS.ErrnoException).code !== 'ENOENT') throw error }
    try { await rename(staging, target) } catch (error) {
      if (moved) await rename(previous, target).catch(() => {})
      throw error
    }
    if (moved) await rm(previous, { recursive: true, force: true })
  } catch (error) {
    if (error instanceof AvatarError) throw error
    throw new AvatarError('io', (error as NodeJS.ErrnoException).code ?? 'write failed')
  } finally {
    await rm(staging, { recursive: true, force: true })
  }
}

/** Deletes the installed copy of `id`; false when there was none. */
export async function removePack(directory: string, id: string): Promise<boolean> {
  const target = join(directory, id)
  const graveyard = join(directory, `.old-${randomBytes(6).toString('hex')}`)
  try { await rename(target, graveyard) } catch (error) {
    if ((error as NodeJS.ErrnoException).code === 'ENOENT') return false
    throw new AvatarError('io', (error as NodeJS.ErrnoException).code ?? 'remove failed')
  }
  await rm(graveyard, { recursive: true, force: true })
  return true
}
