import { test } from 'node:test'
import { strict as assert } from 'node:assert'
import { mkdtemp, readFile, writeFile } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { scryptSync } from 'node:crypto'
import { parsePatch, SettingsStore, verifyPassword } from './settings.js'

test('validates settings and password hashes', async () => {
  assert.deepEqual(parsePatch({ sleepMinutes: 0, homePage: 'miner', minerEnabled: false, avatar: 'night_drive' }), { sleepMinutes: 0, homePage: 'miner', minerEnabled: false, avatar: 'night_drive' })
  for (const bad of [{ sleepMinutes: 61 }, { sleepMinutes: 1.5 }, { homePage: 'other' }, { minerEnabled: null }, { extra: true }, { avatar: 'Night' }, { avatar: '../x' }, { avatar: 'a' }, { avatar: 3 }, { avatar: null }, null]) assert.throws(() => parsePatch(bad))
  const salt = Buffer.alloc(16, 1)
  const encoded = `${salt.toString('hex')}:${scryptSync('secret', salt, 64).toString('hex')}`
  assert.equal(await verifyPassword('secret', encoded), true)
  assert.equal(await verifyPassword('wrong', encoded), false)
  assert.equal(await verifyPassword('secret', 'invalid'), false)
})

test('persists partial updates atomically and refuses unavailable miner', async () => {
  const dir = await mkdtemp(join(tmpdir(), 'nodi-settings-'))
  const path = join(dir, 'settings.json'), state = join(dir, 'state.json')
  const store = new SettingsStore(path, state)
  assert.deepEqual(await store.get(), {
    sleepMinutes: 5, homePage: 'bitcoin', minerEnabled: false, minerAvailable: false, avatar: 'pole_position',
  })
  await assert.rejects(store.patch({ minerEnabled: true }), /unavailable/)
  await Promise.all([store.patch({ sleepMinutes: 10 }), store.patch({ homePage: 'miner' })])
  assert.deepEqual(JSON.parse(await readFile(path, 'utf8')), {
    sleepMinutes: 10, homePage: 'miner', minerEnabled: null, avatar: 'pole_position',
  })
  await writeFile(state, JSON.stringify({ controlAvailable: true, updatedAt: new Date().toISOString() }))
  assert.equal((await store.get()).minerEnabled, true)
  assert.equal((await store.patch({ minerEnabled: true })).minerAvailable, true)
  await writeFile(state, JSON.stringify({ controlAvailable: true, updatedAt: new Date(Date.now() - 121000).toISOString() }))
  assert.equal((await store.get()).minerAvailable, false)
  assert.equal((await store.patch({ minerEnabled: false })).minerEnabled, false)
})

test('the avatar is chosen only among ids the avatar service accepts; the default needs no service', async () => {
  const dir = await mkdtemp(join(tmpdir(), 'nodi-settings-avatar-'))
  const path = join(dir, 'settings.json'), state = join(dir, 'state.json')
  const bare = new SettingsStore(path, state)
  assert.equal((await bare.patch({ avatar: 'pole_position' })).avatar, 'pole_position')
  await assert.rejects(bare.patch({ avatar: 'night_drive' }), /avatar not available/)
  const known = new Set(['pole_position', 'night_drive'])
  const store = new SettingsStore(path, state, false, async (id) => known.has(id))
  assert.equal((await store.patch({ avatar: 'night_drive' })).avatar, 'night_drive')
  assert.equal(JSON.parse(await readFile(path, 'utf8')).avatar, 'night_drive')
  await assert.rejects(store.patch({ avatar: 'aether' }), /avatar not available/)
  assert.equal((await store.get()).avatar, 'night_drive', 'a refused choice changes nothing')
})
