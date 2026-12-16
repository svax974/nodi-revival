import { test } from 'node:test'
import { strict as assert } from 'node:assert'
import { mkdtemp, readFile, writeFile } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { scryptSync } from 'node:crypto'
import { parsePatch, SettingsStore, verifyPassword } from './settings.js'

test('validates settings and password hashes', async () => {
  assert.deepEqual(parsePatch({ sleepMinutes: 0, homePage: 'miner', minerEnabled: false }), { sleepMinutes: 0, homePage: 'miner', minerEnabled: false })
  for (const bad of [{ sleepMinutes: 61 }, { sleepMinutes: 1.5 }, { homePage: 'other' }, { minerEnabled: null }, { extra: true }, null]) assert.throws(() => parsePatch(bad))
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
