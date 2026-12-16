import { test } from 'node:test'
import { strict as assert } from 'node:assert'
import { mkdtemp, readdir, readFile, rm, stat } from 'node:fs/promises'
import { readFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join, resolve } from 'node:path'
import { AvatarError, type AvatarErrorCode } from './avatar-errors.js'
import { CatalogClient } from './avatar-catalog.js'
import { loadManifestChecker } from './avatar-manifest.js'
import { AvatarService } from './avatar-service.js'
import { buildZip, engineRoot, entryFor, fixtureDirectory, newCatalogueKey, signedIndex, startCatalogue, vectorPackSpecs, type FakeCatalogue, type TestCatalogueKey } from './avatar-test-support.js'
import type { IndexEntry } from './avatar-catalog.js'

const checker = loadManifestChecker(resolve(engineRoot, 'standard/avatar-pack.schema.json'))
const png = Buffer.concat([Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]), Buffer.alloc(40)])

interface Rig { directory: string; key: TestCatalogueKey; catalogue: FakeCatalogue; service: AvatarService; logs: string[]; publish: (packs: IndexEntry[], sequence: number, archives?: Record<string, Buffer>) => void; make: () => AvatarService; done: () => Promise<void> }

async function rig(): Promise<Rig> {
  const directory = await mkdtemp(join(tmpdir(), 'nodi-avsvc-'))
  const key = newCatalogueKey()
  const catalogue = await startCatalogue()
  const logs: string[] = []
  const make = () => new AvatarService({
    directory, bundledDirectory: resolve(engineRoot, 'packs'), checker, keys: [key.trusted], log: (line) => logs.push(line),
    client: new CatalogClient({ baseUrl: catalogue.url, allowInsecure: true, timeoutMs: 2000 }),
  })
  const publish = (packs: IndexEntry[], sequence: number, archives: Record<string, Buffer> = {}) => {
    const { bytes, signature } = signedIndex(key, packs, { sequence })
    catalogue.files.set('index.json', bytes); catalogue.files.set('index.json.sig', Buffer.from(signature))
    for (const [name, data] of Object.entries(archives)) catalogue.files.set(name, data)
  }
  return { directory, key, catalogue, service: make(), logs, publish, make, done: async () => { await catalogue.close(); await rm(directory, { recursive: true, force: true }) } }
}

const night = (version: string) => buildZip(vectorPackSpecs('night_drive', version))
async function code(action: () => Promise<unknown>): Promise<AvatarErrorCode | 'no error'> {
  try { await action() } catch (error) { return error instanceof AvatarError ? error.code : 'no error' }
  return 'no error'
}
const statusOf = async (r: Rig, id: string) => (await r.service.view('pole_position')).packs.find((pack) => pack.id === id)

test('lists bundled, installable and unsupported packs after a check', async () => {
  const r = await rig()
  try {
    const aether = readFileSync(resolve(fixtureDirectory, 'aether-1.0.0.zip'))
    const archive = night('1.0.0')
    r.publish([entryFor('night_drive', '1.0.0', archive, { previewFile: 'night.png' }), entryFor('aether', '1.0.0', aether, { kind: 'procedural', painter: 'aether' })], 3, { 'night_drive-1.0.0.zip': archive, 'aether-1.0.0.zip': aether })
    assert.equal((await r.service.view('pole_position')).packs.map((pack) => pack.id).join(), 'pole_position', 'nothing before the first check')
    await r.service.check()
    const view = await r.service.view('pole_position')
    assert.deepEqual(view.packs.map((pack) => [pack.id, pack.status]), [['pole_position', 'bundled'], ['aether', 'unsupported'], ['night_drive', 'notInstalled']])
    assert.equal(view.packs[0]!.removable, false)
    assert.equal(view.packs[0]!.active, true)
    assert.equal(view.packs[1]!.unsupportedReason, 'procedural')
    assert.equal(view.packs[2]!.installable, true)
    assert.equal(view.catalogue.sequence, 3)
    assert.ok(view.catalogue.lastCheckAt)
    assert.deepEqual(await r.service.selectableIds(), ['pole_position'])
  } finally { await r.done() }
})

test('installs, refuses an equal or older version, then updates and removes', async () => {
  const r = await rig()
  try {
    const v1 = night('1.0.0')
    r.publish([entryFor('night_drive', '1.0.0', v1)], 1, { 'night_drive-1.0.0.zip': v1 })
    await r.service.check()
    assert.equal((await r.service.install('night_drive')).version, '1.0.0')
    assert.equal((await stat(join(r.directory, 'night_drive/avatar.json'))).mode & 0o777, 0o644)
    assert.equal((await statusOf(r, 'night_drive'))?.status, 'installed')
    assert.deepEqual(await r.service.selectableIds(), ['pole_position', 'night_drive'])
    assert.equal(await code(() => r.service.install('night_drive')), 'not-newer')
    const v2 = night('1.1.0')
    r.publish([entryFor('night_drive', '1.1.0', v2)], 2, { 'night_drive-1.1.0.zip': v2 })
    await r.service.check()
    assert.equal((await statusOf(r, 'night_drive'))?.status, 'updateAvailable')
    await r.service.install('night_drive')
    assert.match(await readFile(join(r.directory, 'night_drive/avatar.json'), 'utf8'), /"version": "1.1.0"/)
    r.publish([entryFor('night_drive', '1.0.5', v1)], 3, { 'night_drive-1.0.5.zip': v1 })
    await r.service.check()
    assert.equal(await code(() => r.service.install('night_drive')), 'not-newer', 'never install over a newer copy')
    await r.service.remove('night_drive')
    assert.equal((await readdir(r.directory)).includes('night_drive'), false)
    assert.equal(await code(() => r.service.remove('night_drive')), 'not-found')
    assert.equal(await code(() => r.service.remove('pole_position')), 'bundled')
    assert.ok(r.logs.some((line) => line.includes('avatar installed: night_drive 1.1.0')))
    assert.ok(r.logs.every((line) => !/key|secret|password/i.test(line)), 'logs carry ids, versions and reasons only')
  } finally { await r.done() }
})

test('refuses a lower sequence and remembers the highest across restarts', async () => {
  const r = await rig()
  try {
    r.publish([], 5)
    await r.service.check()
    r.publish([], 4)
    assert.equal(await code(() => r.service.check()), 'rollback')
    assert.equal((await r.service.view('pole_position')).catalogue.error?.code, 'rollback')
    assert.equal(await code(() => r.make().check()), 'rollback', 'the highest sequence is persisted')
    r.publish([], 5)
    await r.service.check()
    assert.equal((await r.service.view('pole_position')).catalogue.error, null)
  } finally { await r.done() }
})

test('a tampered or wrongly signed index lists nothing from the catalogue; offline keeps the last good one', async () => {
  const r = await rig()
  try {
    const archive = night('1.0.0')
    r.publish([entryFor('night_drive', '1.0.0', archive)], 1, { 'night_drive-1.0.0.zip': archive })
    await r.service.check()
    const good = r.catalogue.files.get('index.json')!
    const tampered = Buffer.from(good.toString().replace('night_drive', 'night_drivX'))
    r.catalogue.files.set('index.json', tampered)
    assert.equal(await code(() => r.service.check()), 'signature')
    assert.equal((await statusOf(r, 'night_drive')), undefined, 'a refused catalogue is not listed')
    r.publish([entryFor('night_drive', '1.0.0', archive)], 2)
    await r.service.check()
    await r.catalogue.close()
    assert.equal(await code(() => r.service.check()), 'offline')
    assert.equal((await statusOf(r, 'night_drive'))?.status, 'notInstalled', 'a transient failure keeps the verified list')
    assert.equal((await r.service.view('pole_position')).catalogue.error?.code, 'offline')
    assert.equal((await r.make().view('pole_position')).packs.some((pack) => pack.id === 'night_drive'), true, 'the verified cache survives a restart')
  } finally { await rm(r.directory, { recursive: true, force: true }) }
})

test('size and sha256 are checked against the index before anything is written', async () => {
  const r = await rig()
  try {
    const archive = night('1.0.0')
    const entry = entryFor('night_drive', '1.0.0', archive)
    r.publish([entry], 1, { 'night_drive-1.0.0.zip': Buffer.concat([archive.subarray(0, archive.length - 1), Buffer.from([archive[archive.length - 1]! ^ 1])]) })
    await r.service.check()
    assert.equal(await code(() => r.service.install('night_drive')), 'checksum', 'same size, other bytes')
    r.publish([{ ...entry, size: entry.size + 1 }], 2, { 'night_drive-1.0.0.zip': archive })
    await r.service.check()
    assert.equal(await code(() => r.service.install('night_drive')), 'checksum', 'wrong size')
    assert.deepEqual(await readdir(r.directory), ['.catalog-index.json', '.catalog-index.json.sig', '.catalog-state.json'])
  } finally { await r.done() }
})

test('the manifest must match the index entry, and procedural or unknown packs are not installed', async () => {
  const r = await rig()
  try {
    const other = buildZip(vectorPackSpecs('other_pack', '1.0.0'))
    const lying = buildZip(vectorPackSpecs('night_drive', '2.0.0'))
    const aether = readFileSync(resolve(fixtureDirectory, 'aether-1.0.0.zip'))
    const disguised = entryFor('orb_one', '1.0.0', aether)
    r.publish([entryFor('night_drive', '1.0.0', other), entryFor('lying', '1.0.0', lying), disguised, entryFor('aether', '1.0.0', aether, { kind: 'procedural' })], 1,
      { 'night_drive-1.0.0.zip': other, 'lying-1.0.0.zip': lying, 'orb_one-1.0.0.zip': aether })
    await r.service.check()
    assert.equal(await code(() => r.service.install('night_drive')), 'manifest', 'manifest id differs')
    assert.equal(await code(() => r.service.install('lying')), 'manifest', 'manifest id differs from the entry')
    assert.equal(await code(() => r.service.install('orb_one')), 'manifest', 'a procedural manifest behind a vector entry')
    assert.equal(await code(() => r.service.install('aether')), 'unsupported')
    assert.equal(await code(() => r.service.install('absent_pack')), 'not-found')
    assert.deepEqual(await readdir(r.directory), ['.catalog-index.json', '.catalog-index.json.sig', '.catalog-state.json'])
  } finally { await r.done() }
})

test('a hostile archive from a correctly signed catalogue is refused', async () => {
  const r = await rig()
  try {
    const evil = buildZip([{ name: 'avatar.json', data: '{}' }, { name: '../escape.json', data: 'x' }])
    r.publish([entryFor('night_drive', '1.0.0', evil)], 1, { 'night_drive-1.0.0.zip': evil })
    await r.service.check()
    assert.equal(await code(() => r.service.install('night_drive')), 'archive')
    await assert.rejects(stat(join(r.directory, '..', 'escape.json')))
  } finally { await r.done() }
})

test('a bundled id only gives way to a strictly higher installed version', async () => {
  const r = await rig()
  try {
    const same = buildZip(vectorPackSpecs('pole_position', '1.0.0')), higher = buildZip(vectorPackSpecs('pole_position', '1.1.0'))
    r.publish([entryFor('pole_position', '1.0.0', same)], 1, { 'pole_position-1.0.0.zip': same })
    await r.service.check()
    assert.equal((await statusOf(r, 'pole_position'))?.status, 'bundled')
    assert.equal(await code(() => r.service.install('pole_position')), 'not-newer')
    r.publish([entryFor('pole_position', '1.1.0', higher)], 2, { 'pole_position-1.1.0.zip': higher })
    await r.service.check()
    assert.equal((await statusOf(r, 'pole_position'))?.status, 'updateAvailable')
    await r.service.install('pole_position')
    const view = (await statusOf(r, 'pole_position'))!
    assert.deepEqual([view.status, view.version, view.bundledVersion, view.installedVersion, view.removable], ['installed', '1.1.0', '1.0.0', '1.1.0', true])
    await r.service.remove('pole_position')
    assert.equal((await statusOf(r, 'pole_position'))?.version, '1.0.0', 'removing the override returns to the bundled pack')
  } finally { await r.done() }
})

test('one mutation at a time', async () => {
  const r = await rig()
  try {
    r.publish([], 1)
    const first = r.service.check()
    assert.equal(await code(() => r.service.check()), 'busy')
    await first
    assert.equal(await code(() => r.service.check()), 'no error')
  } finally { await r.done() }
})

test('previews come from the pack, else from the catalogue under a size cap, and must be PNGs', async () => {
  const r = await rig()
  try {
    const archive = night('1.0.0')
    r.publish([entryFor('night_drive', '1.0.0', archive, { previewFile: 'night.png' }), entryFor('big_one', '1.0.0', archive, { previewFile: 'big.png' }), entryFor('fake_one', '1.0.0', archive, { previewFile: 'fake.png' })], 1, { 'night_drive-1.0.0.zip': archive })
    r.catalogue.files.set('night.png', png)
    r.catalogue.files.set('big.png', Buffer.concat([png, Buffer.alloc(300_000)]))
    r.catalogue.files.set('fake.png', Buffer.from('<html>not an image</html>'))
    await r.service.check()
    assert.deepEqual(await r.service.preview('night_drive'), png)
    assert.equal(await r.service.preview('big_one'), null, 'over 256 KB')
    assert.equal(await r.service.preview('fake_one'), null, 'not a PNG')
    assert.equal(await r.service.preview('nothing_here'), null)
    const bundled = await r.service.preview('pole_position')
    assert.ok(bundled && bundled.subarray(1, 4).toString() === 'PNG', 'the bundled pack serves its own preview')
    const hits = r.catalogue.hits.filter((hit) => hit === 'night.png').length
    await r.service.preview('night_drive')
    assert.equal(r.catalogue.hits.filter((hit) => hit === 'night.png').length, hits, 'repeated previews are served from memory')
    await r.service.install('night_drive')
    assert.equal((await r.service.preview('night_drive'))!.subarray(1, 4).toString(), 'PNG', 'the installed pack serves its own preview')
  } finally { await r.done() }
})
