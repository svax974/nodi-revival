import { spawn } from 'node:child_process'
import { randomBytes, scryptSync } from 'node:crypto'
import { access, mkdir, mkdtemp, rm, writeFile } from 'node:fs/promises'
import { createServer } from 'node:net'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { setTimeout as delay } from 'node:timers/promises'
import { fileURLToPath } from 'node:url'
import { parseArgs } from 'node:util'

const root = fileURLToPath(new URL('../', import.meta.url))
const host = '127.0.0.1'
const stop = new AbortController()
const children = new Set()

for (const signal of ['SIGINT', 'SIGTERM']) {
  process.once(signal, () => {
    stop.abort()
    for (const { child } of children) child.kill()
  })
}

function launch(command, args, { cwd = root, env = {} } = {}) {
  stop.signal.throwIfAborted()
  const child = spawn(command, args, { cwd, env: { ...process.env, ...env }, stdio: 'inherit' })
  const finished = new Promise((resolve) => {
    child.once('error', (error) => resolve(error))
    child.once('exit', (code, signal) => resolve(code === 0 ? null : new Error(`${command} s’est arrêté (${code ?? signal}).`)))
  })
  const running = { child, finished }
  children.add(running)
  void finished.then(() => children.delete(running))
  return finished
}

async function prepare(command, args, options) {
  const error = await launch(command, args, options)
  stop.signal.throwIfAborted()
  if (error) throw error
}

function serve(command, args, options) {
  void launch(command, args, options).then((error) => {
    if (!stop.signal.aborted) stop.abort(error ?? new Error(`${command} s’est arrêté.`))
  })
}

function localPort(...reserved) {
  return new Promise((resolve, reject) => {
    const socket = createServer()
    socket.once('error', reject)
    socket.listen(0, host, () => {
      const { port } = socket.address()
      socket.close((error) => {
        if (error) reject(error)
        else if (reserved.includes(port)) resolve(localPort(...reserved))
        else resolve(port)
      })
    })
  })
}

async function ready(url) {
  for (let attempt = 0; attempt < 50; attempt += 1) {
    stop.signal.throwIfAborted()
    const response = await fetch(url, { signal: AbortSignal.any([stop.signal, AbortSignal.timeout(600)]) }).catch(() => null)
    if (response?.ok) {
      await response.body?.cancel()
      return
    }
    await response?.body?.cancel()
    await delay(200, undefined, { signal: stop.signal })
  }
  throw new Error(`Délai dépassé en attendant ${url}`)
}

async function main() {
  const { values } = parseArgs({ options: {
    help: { type: 'boolean', short: 'h' },
    port: { type: 'string', default: '5173' },
    scenario: { type: 'string', default: 'ready' },
  } })
  if (values.help) {
    console.log('Usage : ./start_ui.sh [--port 5173] [--scenario ready|sync|thermal]')
    return
  }
  const [major, minor] = process.versions.node.split('.').map(Number)
  if (major < 22 || (major === 22 && minor < 12)) throw new Error('Node.js 22.12 ou plus récent est requis.')
  const uiPort = Number(values.port)
  if (!/^\d+$/.test(values.port) || uiPort < 1024 || uiPort > 65535) throw new Error('Le port doit être compris entre 1024 et 65535.')
  if (!['ready', 'sync', 'thermal'].includes(values.scenario)) throw new Error('Scénario inconnu. Choisis ready, sync ou thermal.')

  const screenSource = join(root, 'hardware/screen-agent-go')
  const runtime = await mkdtemp(join(tmpdir(), 'nodi-ui-'))
  const data = join(root, 'data/demo')
  try {
    await prepare('go', ['version'], { cwd: screenSource })
    const installed = await Promise.all(['vite', 'tsx'].map((name) =>
      access(join(root, 'node_modules', name, 'package.json')).then(() => true, () => false)))
    if (!installed.every(Boolean)) await prepare('npm', ['ci', '--include=dev'])
    await prepare('npm', ['run', 'build', '-w', '@nodi/sdk'])
    const binary = join(runtime, 'nodi-screen')
    await prepare('go', ['build', '-o', binary, '.'], { cwd: screenSource, env: { CGO_ENABLED: '0' } })
    await mkdir(data, { recursive: true, mode: 0o700 })
    const apiPort = await localPort(uiPort)
    const screenPort = await localPort(uiPort, apiPort)
    const origin = `http://${host}:${uiPort}`
    const api = `http://${host}:${apiPort}`
    const screen = `http://${host}:${screenPort}`
    const password = 'nodi-demo'
    const salt = randomBytes(16)
    const token = randomBytes(32).toString('hex')
    const tokenPath = join(runtime, 'screen.token')
    const screenConfig = join(runtime, 'screen.json')
    await writeFile(tokenPath, token, { mode: 0o600 })
    await writeFile(screenConfig, JSON.stringify({
      apiUrl: `${api}/api/screen`,
      settingsUrl: `${api}/api/settings`,
      settingsTokenPath: tokenPath,
      avatarDir: join(data, 'avatars'),
      pollSeconds: 5,
    }))

    serve(process.execPath, ['--import', 'tsx', 'services/api/src/server.ts'], { env: {
      PORT: String(apiPort),
      NODI_DEMO: 'true',
      NODI_DEMO_SCENARIO: values.scenario,
      STORE_DATA_PATH: join(data, 'store.json'),
      SETTINGS_DATA_PATH: join(data, 'settings.json'),
      NODI_SETTINGS_ORIGIN: origin,
      NODI_SETTINGS_PASSWORD_HASH: `${salt.toString('hex')}:${scryptSync(password, salt, 64).toString('hex')}`,
      NODI_SCREEN_TOKEN: token,
    } })
    await ready(`${api}/api/status`)
    serve(binary, ['-config', screenConfig, '-emulate', `${host}:${screenPort}`])
    await ready(`${screen}/screen`)
    serve(process.execPath, [join(root, 'node_modules/vite/bin/vite.js'), '--host', host, '--port', String(uiPort), '--strictPort'], {
      cwd: join(root, 'apps/control-ui'),
      env: { NODE_ENV: 'development', NODI_API_PROXY: api, NODI_LCD_PROXY: screen, VITE_NODI_EMULATOR: 'true' },
    })
    await ready(`${origin}/api/health`)
    await ready(`${origin}/screen`)
    console.log(`\nCockpit  ${origin}/\nLCD      ${origin}/screen\nMot de passe des réglages de démo  ${password}\nCtrl+C pour arrêter.\n`)
    if (!stop.signal.aborted) await new Promise((resolve) => stop.signal.addEventListener('abort', resolve, { once: true }))
    stop.signal.throwIfAborted()
  } finally {
    const running = [...children]
    for (const { child } of running) child.kill()
    await Promise.all(running.map(({ finished }) => finished))
    await rm(runtime, { force: true, recursive: true })
  }
}

try {
  await main()
} catch (error) {
  const cause = stop.signal.reason ?? error
  if (cause?.name !== 'AbortError') {
    console.error(cause instanceof Error ? cause.message : cause)
    process.exitCode = 1
  }
}
