import { test } from 'node:test'
import { strict as assert } from 'node:assert'
import { mkdtemp, mkdir, readdir, readFile, rm, stat, utimes, writeFile } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { AvatarError } from './avatar-errors.js'
import { cleanStale, installPack, removePack, safeTarget } from './avatar-install.js'
import type { ZipFile } from './avatar-zip.js'

const file = (name: string, text: string): ZipFile => ({ name, data: Buffer.from(text) })
const scratch = () => mkdtemp(join(tmpdir(), 'nodi-avatars-'))

test('installs with world-readable modes whatever the umask, and leaves no temporary directory', async () => {
  const directory = await scratch()
  const previousMask = process.umask(0o077)
  try { await installPack(directory, 'night_drive', [file('avatar.json', '{"v":1}'), file('parts/eyes.json', '{}')]) } finally { process.umask(previousMask) }
  assert.equal((await stat(join(directory, 'night_drive'))).mode & 0o777, 0o755)
  assert.equal((await stat(join(directory, 'night_drive/parts'))).mode & 0o777, 0o755)
  assert.equal((await stat(join(directory, 'night_drive/avatar.json'))).mode & 0o777, 0o644)
  assert.deepEqual(await readdir(directory), ['night_drive'])
  await rm(directory, { recursive: true })
})

test('replaces a previous version atomically and drops the old copy', async () => {
  const directory = await scratch()
  await installPack(directory, 'night_drive', [file('avatar.json', 'one'), file('gone.json', 'only in v1')])
  await installPack(directory, 'night_drive', [file('avatar.json', 'two')])
  assert.equal(await readFile(join(directory, 'night_drive/avatar.json'), 'utf8'), 'two')
  assert.deepEqual(await readdir(join(directory, 'night_drive')), ['avatar.json'])
  assert.deepEqual(await readdir(directory), ['night_drive'])
  await rm(directory, { recursive: true })
})

test('a failed install leaves the previous version untouched and cleans up', async () => {
  const directory = await scratch()
  await installPack(directory, 'night_drive', [file('avatar.json', 'one')])
  // A file and a directory of the same name cannot both be written.
  await assert.rejects(installPack(directory, 'night_drive', [file('avatar.json', 'two'), file('x', 'a'), file('x/y', 'b')]), (error: unknown) => error instanceof AvatarError && error.code === 'io')
  assert.equal(await readFile(join(directory, 'night_drive/avatar.json'), 'utf8'), 'one')
  assert.deepEqual(await readdir(directory), ['night_drive'])
  await rm(directory, { recursive: true })
})

test('refuses an entry that would be written outside the extraction directory', async () => {
  const directory = await scratch()
  assert.throws(() => safeTarget('/tmp/stage', '../evil'), /escapes/)
  assert.throws(() => safeTarget('/tmp/stage', '/etc/passwd'), /escapes/)
  assert.throws(() => safeTarget('/tmp/stage', 'a/../../evil'), /escapes/)
  assert.throws(() => safeTarget('/tmp/stage', '..'), /escapes/)
  assert.equal(safeTarget('/tmp/stage', 'parts/eyes.json'), '/tmp/stage/parts/eyes.json')
  await assert.rejects(installPack(directory, 'night_drive', [file('../evil.json', 'x')]), (error: unknown) => error instanceof AvatarError && error.code === 'archive')
  assert.deepEqual(await readdir(directory), [])
  await assert.rejects(stat(join(directory, '..', 'evil.json')))
  await rm(directory, { recursive: true })
})

test('removes an installed pack and says when there was none', async () => {
  const directory = await scratch()
  await installPack(directory, 'night_drive', [file('avatar.json', 'one')])
  assert.equal(await removePack(directory, 'night_drive'), true)
  assert.equal(await removePack(directory, 'night_drive'), false)
  assert.deepEqual(await readdir(directory), [])
  await rm(directory, { recursive: true })
})

test('cleans interrupted installs only when they are stale', async () => {
  const directory = await scratch()
  await mkdir(join(directory, '.tmp-old')); await mkdir(join(directory, '.old-old')); await mkdir(join(directory, '.tmp-fresh')); await mkdir(join(directory, 'night_drive'))
  await writeFile(join(directory, '.catalog-state.json'), '{}')
  const longAgo = new Date(Date.now() - 3_600_000)
  await utimes(join(directory, '.tmp-old'), longAgo, longAgo); await utimes(join(directory, '.old-old'), longAgo, longAgo)
  await cleanStale(directory)
  assert.deepEqual((await readdir(directory)).sort(), ['.catalog-state.json', '.tmp-fresh', 'night_drive'])
  await rm(directory, { recursive: true })
})
