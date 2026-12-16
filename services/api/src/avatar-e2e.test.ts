import { test } from 'node:test'
import { strict as assert } from 'node:assert'
import { type ChildProcess, spawn } from 'node:child_process'
import { randomBytes, scryptSync } from 'node:crypto'
import { mkdtemp, readdir, rm, stat, writeFile } from 'node:fs/promises'
import { createServer } from 'node:net'
import { tmpdir } from 'node:os'
import { dirname, join, resolve } from 'node:path'
import { setTimeout as delay } from 'node:timers/promises'
import { fileURLToPath } from 'node:url'
import { buildZip, entryFor, newCatalogueKey, signedIndex, startCatalogue, vectorPackSpecs } from './avatar-test-support.js'

/**
 * End to end against the real server process (demo mode, loopback only): the
 * routes, the settings session cookie, the origin check and the avatar choice,
 * with a fake signed catalogue on the loopback. Nothing leaves the machine.
 */
const serverFile = resolve(dirname(fileURLToPath(import.meta.url)), 'server.js')
const password = 'e2e-password'

async function freePort(): Promise<number> {
  return new Promise((done, fail) => {
    const probe = createServer()
    probe.once('error', fail)
    probe.listen(0, '127.0.0.1', () => { const { port } = probe.address() as { port: number }; probe.close(() => done(port)) })
  })
}

async function waitFor(base: string): Promise<void> {
  for (let attempt = 0; attempt < 100; attempt += 1) {
    if ((await fetch(`${base}/api/health`).catch(() => null))?.ok) return
    await delay(100)
  }
  throw new Error('the API did not start')
}

test('avatar management through the real API: reads are open, every mutation needs the settings session', async () => {
  const work = await mkdtemp(join(tmpdir(), 'nodi-e2e-'))
  const key = newCatalogueKey()
  const catalogue = await startCatalogue()
  const archive = buildZip(vectorPackSpecs('night_drive', '1.0.0'))
  const aether = Buffer.from('not used')
  const { bytes, signature } = signedIndex(key, [entryFor('night_drive', '1.0.0', archive), entryFor('orb_one', '1.0.0', aether, { kind: 'procedural' })])
  catalogue.files.set('index.json', bytes); catalogue.files.set('index.json.sig', Buffer.from(signature)); catalogue.files.set('night_drive-1.0.0.zip', archive)
  const port = await freePort()
  const base = `http://127.0.0.1:${port}`
  const salt = randomBytes(16)
  const publicKey = (key.trusted.key.export({ format: 'der', type: 'spki' }) as Buffer).subarray(-32).toString('base64')
  const keys = join(work, 'trusted-keys.json')
  await writeFile(keys, JSON.stringify({ schemaVersion: 1, keys: [{ keyId: key.keyId, publicKey }] }))
  let child: ChildProcess | undefined
  try {
    child = spawn(process.execPath, ['--max-old-space-size=128', serverFile], {
      stdio: 'ignore',
      env: {
        PATH: process.env.PATH ?? '', PORT: String(port), NODI_DEMO: 'true', NODI_DEMO_SCENARIO: 'ready',
        STORE_DATA_PATH: join(work, 'store.json'), SETTINGS_DATA_PATH: join(work, 'settings.json'), NODI_AVATAR_DIR: join(work, 'avatars'),
        NODI_SETTINGS_ORIGIN: base, NODI_SETTINGS_PASSWORD_HASH: `${salt.toString('hex')}:${scryptSync(password, salt, 64).toString('hex')}`,
        NODI_SCREEN_TOKEN: 'screen-token', NODI_AVATAR_CATALOG_URL: catalogue.url, NODI_AVATAR_ALLOW_INSECURE_URL: '1',
        NODI_AVATAR_TRUSTED_KEYS: keys,
      },
    })
    await waitFor(base)

    const send = async (method: string, path: string, init: { body?: unknown; cookie?: string; origin?: string } = {}) => {
      const headers: Record<string, string> = { 'content-type': 'application/json' }
      if (init.cookie) headers.cookie = init.cookie
      if (init.origin) headers.origin = init.origin
      const response = await fetch(`${base}${path}`, { method, headers, body: init.body === undefined ? undefined : JSON.stringify(init.body) })
      const type = response.headers.get('content-type') ?? ''
      return { status: response.status, type, setCookie: response.headers.get('set-cookie'), body: type.includes('json') ? await response.json() as Record<string, unknown> : null }
    }

    // Reads are open.
    const list = await send('GET', '/api/avatars')
    assert.equal(list.status, 200)
    assert.equal(list.body?.active, 'pole_position')
    assert.deepEqual((list.body?.packs as Array<{ id: string }>).map((pack) => pack.id), ['pole_position'])
    const preview = await fetch(`${base}/api/avatars/pole_position/preview`)
    assert.equal(preview.status, 200)
    assert.equal(preview.headers.get('content-type'), 'image/png')
    assert.equal((await fetch(`${base}/api/avatars/nothing_here/preview`)).status, 404)

    // Mutations are refused without the session, without the origin, with a foreign origin.
    for (const [method, path, body] of [['POST', '/api/settings/avatars/check', undefined], ['POST', '/api/settings/avatars/install', { id: 'night_drive' }], ['DELETE', '/api/settings/avatars/night_drive', undefined]] as const) {
      assert.equal((await send(method, path, { body, origin: base })).status, 401, `${method} ${path} without a session`)
    }
    assert.equal(catalogue.hits.length, 0, 'an unauthenticated request never triggers an outbound fetch')

    const login = await send('POST', '/api/settings/login', { body: { password }, origin: base })
    assert.equal(login.status, 200)
    const cookie = (login.setCookie ?? '').split(';')[0]!
    assert.match(login.setCookie ?? '', /Path=\/api\/settings;/)
    assert.equal((await send('POST', '/api/settings/avatars/check', { cookie })).status, 403, 'session without origin')
    assert.equal((await send('POST', '/api/settings/avatars/check', { cookie, origin: 'https://evil.example' })).status, 403, 'foreign origin')
    assert.equal(catalogue.hits.length, 0)

    // With the session: check, install, choose, list.
    assert.equal((await send('POST', '/api/settings/avatars/check', { cookie, origin: base })).status, 200)
    assert.equal((await send('POST', '/api/settings/avatars/install', { cookie, origin: base, body: { id: '../x' } })).status, 400)
    const unsupported = await send('POST', '/api/settings/avatars/install', { cookie, origin: base, body: { id: 'orb_one' } })
    assert.deepEqual([unsupported.status, unsupported.body?.code], [422, 'unsupported'])
    const installed = await send('POST', '/api/settings/avatars/install', { cookie, origin: base, body: { id: 'night_drive' } })
    assert.equal(installed.status, 200)
    assert.equal((installed.body?.packs as Array<{ id: string; status: string }>).find((pack) => pack.id === 'night_drive')?.status, 'installed')
    assert.equal((await stat(join(work, 'avatars/night_drive/avatar.json'))).mode & 0o777, 0o644)
    assert.equal((await send('POST', '/api/settings/avatars/install', { cookie, origin: base, body: { id: 'night_drive' } })).body?.code, 'not-newer')

    assert.equal((await send('PATCH', '/api/settings', { cookie, origin: base, body: { avatar: 'night_drive' } })).body?.avatar, 'night_drive')
    for (const bad of ['nothing_here', 'orb_one', '../x', 'NIGHT', 7]) assert.equal((await send('PATCH', '/api/settings', { cookie, origin: base, body: { avatar: bad } })).status, 400, `avatar ${String(bad)}`)
    const screen = await fetch(`${base}/api/settings`, { headers: { authorization: 'Bearer screen-token', 'x-nodi-screen-local': '1' } })
    assert.equal((await screen.json() as { avatar: string }).avatar, 'night_drive', 'the screen agent reads the choice')

    // Removing the chosen pack puts the default back.
    assert.equal((await send('DELETE', '/api/settings/avatars/pole_position', { cookie, origin: base })).body?.code, 'bundled')
    const removed = await send('DELETE', '/api/settings/avatars/night_drive', { cookie, origin: base })
    assert.equal(removed.status, 200)
    assert.equal(removed.body?.active, 'pole_position')
    assert.deepEqual((await readdir(join(work, 'avatars'))).filter((name) => !name.startsWith('.')), [])
    assert.equal((await send('GET', '/api/settings/avatars/check', { cookie })).status, 404)
  } finally {
    child?.kill('SIGTERM')
    await catalogue.close()
    await rm(work, { recursive: true, force: true })
  }
})
