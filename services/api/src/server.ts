import { createServer, type IncomingMessage, type ServerResponse } from 'node:http'
import { fileURLToPath } from 'node:url'
import { dirname, resolve } from 'node:path'
import { CatalogStore } from './catalog-store.js'
import { getBitcoinStatus, getDeviceStatus, getMinerStatus } from './status.js'
import { randomBytes, timingSafeEqual } from 'node:crypto'
import { SettingsStore, verifyPassword } from './settings.js'
import { loraEnabled, loraRequest, loraSummary, type LoraSummary } from './lora.js'
import { avatarServiceFromEnv } from './avatar-config.js'
import { handleAvatarRoute } from './avatar-routes.js'

const here = dirname(fileURLToPath(import.meta.url))
const repositoryRoot = resolve(here, '../../..')
const port = Number(process.env.PORT ?? 8787)
const demo = process.env.NODI_DEMO === 'true'
const listenHost = demo ? '127.0.0.1' : '0.0.0.0'
const demoData = resolve(repositoryRoot, 'data/demo')
const quorum = Math.max(1, Number(process.env.STORE_QUORUM ?? 5))
const approvalPercent = Math.max(1, Math.min(100, Number(process.env.STORE_APPROVAL_PERCENT ?? 66)))
const statusCacheMs = Math.max(0, Number(process.env.STATUS_CACHE_MS ?? 3000))

const store = await CatalogStore.create({
  statePath: process.env.STORE_DATA_PATH ?? (demo ? resolve(demoData, 'store.json') : resolve(repositoryRoot, 'data/store/store.json')),
  seedDirectories: (process.env.CATALOG_DIRS ?? `${resolve(repositoryRoot, 'catalog')},${resolve(repositoryRoot, 'examples')}`)
    .split(',').map((path) => path.trim()).filter(Boolean),
  quorum,
  approvalPercent,
})

function json(response: ServerResponse, status: number, body: unknown): void {
  const payload = JSON.stringify(body)
  response.writeHead(status, {
    'content-type': 'application/json; charset=utf-8',
    'content-length': Buffer.byteLength(payload),
    'cache-control': 'no-store',
    'content-security-policy': "default-src 'none'",
    'x-content-type-options': 'nosniff',
    'x-frame-options': 'DENY',
  })
  response.end(payload)
}

async function readJson(request: IncomingMessage): Promise<unknown> {
  const chunks: Buffer[] = []
  let size = 0
  for await (const chunk of request) {
    const buffer = Buffer.from(chunk)
    size += buffer.length
    if (size > 1_000_000) throw new Error('request body exceeds 1 MB')
    chunks.push(buffer)
  }
  if (chunks.length === 0) return {}
  return JSON.parse(Buffer.concat(chunks).toString('utf8'))
}

function errorStatus(message: string): number {
  if (message.includes('not found')) return 404
  if (message.includes('not approved') || message.includes('only candidate')) return 409
  return 400
}

type Snapshot = {
  status: {
    generatedAt: string
    bitcoin: Awaited<ReturnType<typeof getBitcoinStatus>>
    miner: Awaited<ReturnType<typeof getMinerStatus>>
    device: Awaited<ReturnType<typeof getDeviceStatus>>
    lora?: LoraSummary
    attention: Array<{ level: 'error' | 'info' | 'warning'; code: string; message: string }>
  }
  apps: ReturnType<CatalogStore['list']>
}

async function buildSnapshot(): Promise<Snapshot> {
  const [bitcoin, miner, device, lora] = await Promise.all([
    getBitcoinStatus(), demo ? settings.get().then(({ minerEnabled }) => getMinerStatus(minerEnabled)) : getMinerStatus(), getDeviceStatus(), loraSummary(),
  ])
  const apps = store.list()
  const attention: Snapshot['status']['attention'] = []
  if (bitcoin.status === 'offline') attention.push({ level: 'error', code: 'bitcoin.offline', message: 'Bitcoin RPC est hors ligne' })
  if (bitcoin.stale) attention.push({ level: 'warning', code: 'bitcoin.stale', message: 'Bitcoin RPC lent: dernier état connu affiché' })
  if (bitcoin.status === 'syncing' && !bitcoin.stale) attention.push({ level: 'info', code: 'bitcoin.syncing', message: `Bitcoin synchronise ${bitcoin.progress.toFixed(2)}%` })
  if (miner.status === 'thermal-stop') attention.push({ level: 'error', code: 'miner.thermal', message: 'Le mineur a été arrêté par la limite thermique' })
  if (miner.status === 'paused-sync') attention.push({ level: 'info', code: 'miner.sync', message: 'Mineur en pause pendant la synchronisation Bitcoin' })
  if (miner.status === 'blocked') attention.push({ level: 'warning', code: 'miner.blocked', message: 'Le mineur attend une configuration valide' })
  if (device.temperatureC !== null && device.temperatureC >= Number(process.env.MINER_MAX_TEMP_C ?? 75)) {
    attention.push({ level: 'error', code: 'device.temperature', message: `Température élevée: ${device.temperatureC}°C` })
  }
  const candidates = apps.filter((app) => app.manifest.governance.status === 'candidate' && app.tally.decision === 'pending').length
  if (candidates > 0) attention.push({ level: 'info', code: 'store.votes', message: `${candidates} app(s) attendent le vote` })

  return { status: { generatedAt: new Date().toISOString(), bitcoin, miner, device, lora, attention }, apps }
}

// One snapshot for every cockpit tab, screen poll and health probe. A 3 s TTL
// (and a single in-flight request) keeps the Bitcoin RPC and the miner log from
// being hit several times per second by independent clients.
let snapshotCache: { at: number; value: Snapshot } | null = null
let snapshotInFlight: Promise<Snapshot> | null = null

async function aggregateStatus(): Promise<Snapshot> {
  if (demo) return buildSnapshot()
  if (snapshotCache && Date.now() - snapshotCache.at < statusCacheMs) return snapshotCache.value
  if (snapshotInFlight) return snapshotInFlight
  snapshotInFlight = buildSnapshot()
    .then((value) => {
      snapshotCache = { at: Date.now(), value }
      return value
    })
    .finally(() => { snapshotInFlight = null })
  return snapshotInFlight
}

const avatars = avatarServiceFromEnv(
  process.env, resolve(repositoryRoot, 'hardware/screen-agent-go/avatar'),
  demo ? resolve(demoData, 'avatars') : '/var/lib/nodi/avatars', (message) => console.log(message),
)
const settings = new SettingsStore(
  process.env.SETTINGS_DATA_PATH ?? (demo ? resolve(demoData, 'settings.json') : '/data/settings/settings.json'),
  process.env.MINER_STATE_PATH ?? './data/miner/state.json',
  demo,
  async (id) => (await avatars.selectableIds()).includes(id),
)
const sessions = new Map<string, number>()
const sessionTtl = 12 * 60 * 60 * 1000
const loginAttempts: number[] = []
function configuredOrigin(): string | null {
  try {
    const origin = process.env.NODI_SETTINGS_ORIGIN ?? ''
    const parsed = new URL(origin)
    const localDemo = demo && parsed.protocol === 'http:' && parsed.hostname === '127.0.0.1'
    return (parsed.protocol === 'https:' || localDemo) && parsed.origin === origin ? origin : null
  } catch { return null }
}
function browserSession(request: IncomingMessage): boolean {
  const token = request.headers.cookie?.split(';').map((part) => part.trim()).find((part) => part.startsWith('nodi_settings='))?.slice('nodi_settings='.length)
  if (!token) return false
  const expires = sessions.get(token)
  if (!expires || expires <= Date.now()) { sessions.delete(token); return false }
  return true
}
function screenSession(request: IncomingMessage): boolean {
  const configured = process.env.NODI_SCREEN_TOKEN
  const supplied = request.headers.authorization?.match(/^Bearer (.+)$/)?.[1]
  if (request.headers['x-nodi-screen-local'] !== '1' || !configured || !supplied) return false
  const a = Buffer.from(configured), b = Buffer.from(supplied)
  return a.length === b.length && timingSafeEqual(a, b)
}
function sameOrigin(request: IncomingMessage): boolean {
  const origin = configuredOrigin()
  return origin !== null && request.headers.origin === origin
}

function browserSettingsConfigured(): boolean {
  return configuredOrigin() !== null && /^[a-f\d]{32}:[a-f\d]{128}$/i.test(process.env.NODI_SETTINGS_PASSWORD_HASH ?? '')
}

/** Same protection as a browser settings mutation: configured, signed in, same origin. Answers the refusal itself. */
function authorizeMutation(request: IncomingMessage, response: ServerResponse): boolean {
  if (!browserSettingsConfigured()) { json(response, 503, { error: 'Les réglages web ne sont pas encore configurés.' }); return false }
  if (!browserSession(request)) { json(response, 401, { error: 'Authentification requise.' }); return false }
  if (!sameOrigin(request)) { json(response, 403, { error: 'Utilisez l’adresse HTTPS configurée pour le cockpit.' }); return false }
  return true
}

function settingsCookie(token: string, maxAge: number): string {
  const secure = configuredOrigin()?.startsWith('http:') ? '' : '; Secure'
  return `nodi_settings=${token}; Path=/api/settings; HttpOnly; SameSite=Strict; Max-Age=${maxAge}${secure}`
}

const server = createServer(async (request, response) => {
  const method = request.method ?? 'GET'
  if (demo && !/^127\.0\.0\.1(?::\d+)?$/.test(request.headers.host ?? '')) {
    json(response, 403, { error: 'Le mode démo est disponible sur 127.0.0.1.' }); return
  }
  const url = new URL(request.url ?? '/', 'http://localhost')
  try {
    if (url.pathname === '/api/settings/login' && method === 'POST') {
      if (!browserSettingsConfigured()) { json(response, 503, { error: 'Les réglages web ne sont pas encore configurés.' }); return }
      if (!sameOrigin(request)) { json(response, 403, { error: 'Utilisez l’adresse HTTPS configurée pour le cockpit.' }); return }
      const body = await readJson(request) as { password?: unknown } | null
      const now = Date.now()
      while (loginAttempts.length && loginAttempts[0]! <= now - 60_000) loginAttempts.shift()
      if (loginAttempts.length >= 10) {
        response.setHeader('retry-after', '60')
        json(response, 429, { error: 'Trop de tentatives. Réessayez dans une minute.' }); return
      }
      loginAttempts.push(now)
      if (!await verifyPassword(body?.password, process.env.NODI_SETTINGS_PASSWORD_HASH)) {
        json(response, 401, { error: 'Mot de passe incorrect.' }); return
      }
      for (const [token, expiry] of sessions) if (expiry <= Date.now()) sessions.delete(token)
      if (sessions.size >= 100) sessions.delete(sessions.keys().next().value as string)
      const token = randomBytes(32).toString('hex')
      sessions.set(token, Date.now() + sessionTtl)
      response.setHeader('set-cookie', settingsCookie(token, 43200))
      json(response, 200, { ok: true }); return
    }
    if (url.pathname === '/api/settings/logout' && method === 'POST') {
      if (!sameOrigin(request)) { json(response, 403, { error: 'invalid origin' }); return }
      const token = request.headers.cookie?.split(';').map((part) => part.trim()).find((part) => part.startsWith('nodi_settings='))?.slice('nodi_settings='.length)
      if (token) sessions.delete(token)
      response.setHeader('set-cookie', settingsCookie('', 0))
      json(response, 200, { ok: true }); return
    }
    if (url.pathname === '/api/settings' && (method === 'GET' || method === 'PATCH')) {
      const screen = screenSession(request)
      if (!screen && request.headers['x-nodi-screen-local'] !== '1' && !browserSettingsConfigured()) {
        json(response, 503, { error: 'Les réglages web ne sont pas encore configurés.' }); return
      }
      if (!screen && !browserSession(request)) { json(response, 401, { error: 'Authentification requise.' }); return }
      if (method === 'PATCH' && !screen && !sameOrigin(request)) { json(response, 403, { error: 'Utilisez l’adresse HTTPS configurée pour le cockpit.' }); return }
      if (method === 'GET') json(response, 200, await settings.get())
      else json(response, 200, await settings.patch(await readJson(request)))
      return
    }
    if (await handleAvatarRoute({ request, response, url, method, service: avatars, settings, authorize: authorizeMutation, json, readJson })) return
    const meshPath = url.pathname === '/api/lora/snapshot' && method === 'GET' ? 'snapshot'
      : url.pathname === '/api/lora/messages' && method === 'POST' ? 'messages' : null
    if (meshPath) {
      if (!loraEnabled) { json(response, 404, { error: 'radio_disabled' }); return }
      if (!browserSession(request)) { json(response, 401, { error: 'unauthorized' }); return }
      if (meshPath === 'messages' && !sameOrigin(request)) { json(response, 403, { error: 'invalid_origin' }); return }
      const input = meshPath === 'messages' ? await readJson(request) : undefined
      try {
        const upstream = await loraRequest(meshPath, input)
        json(response, upstream.status === 401 ? 502 : upstream.status, upstream.body)
      } catch {
        json(response, 503, { error: meshPath === 'messages' ? 'submission_unknown' : 'radio_unavailable' })
      }
      return
    }
    if (method === 'GET' && url.pathname === '/api/health') {
      json(response, 200, { ok: true, service: 'nodi-api', version: '0.1.0' })
      return
    }
    if (method === 'GET' && url.pathname === '/api/status') {
      json(response, 200, (await aggregateStatus()).status)
      return
    }
    if (method === 'GET' && url.pathname === '/api/screen') {
      const { status, apps } = await aggregateStatus()
      json(response, 200, {
        generatedAt: status.generatedAt,
        bitcoin: status.bitcoin,
        miner: status.miner,
        device: status.device,
        lora: status.lora,
        store: {
          core: apps.filter((app) => app.manifest.governance.status === 'core').length,
          approved: apps.filter((app) => app.manifest.governance.status === 'approved' || app.tally.decision === 'approved').length,
          candidates: apps.filter((app) => app.manifest.governance.status === 'candidate' && app.tally.decision === 'pending').length,
        },
        attention: status.attention[0] ?? null,
      })
      return
    }
    if (method === 'GET' && url.pathname === '/api/apps') {
      json(response, 200, { apps: store.list(), governance: { quorum, approvalPercent } })
      return
    }
    if (method === 'GET' && url.pathname === '/api/audit') {
      json(response, 200, { events: store.audit(Number(url.searchParams.get('limit') ?? 100)) })
      return
    }

    const appMatch = url.pathname.match(/^\/api\/apps\/([a-z0-9-]+)$/)
    if (method === 'GET' && appMatch?.[1]) {
      const app = store.get(appMatch[1])
      json(response, app ? 200 : 404, app ?? { error: 'app not found' })
      return
    }

    const voteMatch = url.pathname.match(/^\/api\/apps\/([a-z0-9-]+)\/votes$/)
    if (method === 'POST' && voteMatch?.[1]) {
      const body = await readJson(request) as { choice?: unknown; voterId?: unknown }
      json(response, 200, await store.vote(voteMatch[1], body.voterId, body.choice))
      return
    }

    const installMatch = url.pathname.match(/^\/api\/apps\/([a-z0-9-]+)\/install-requests$/)
    if (method === 'POST' && installMatch?.[1]) {
      const body = await readJson(request) as { operatorId?: unknown }
      json(response, 202, await store.requestInstall(installMatch[1], body.operatorId))
      return
    }

    if (method === 'POST' && url.pathname === '/api/proposals') {
      const body = await readJson(request) as { manifest?: unknown; proposerId?: unknown }
      json(response, 201, await store.propose(body.manifest, body.proposerId))
      return
    }

    json(response, 404, { error: 'route not found' })
  } catch (error) {
    const message = error instanceof Error ? error.message : String(error)
    json(response, errorStatus(message), { error: message })
  }
})

server.listen(port, listenHost, () => {
  console.log(`NOD-I API listening on http://${listenHost}:${port}`)
})

function shutdown(signal: string): void {
  console.log(`Received ${signal}; stopping API`)
  server.close(() => process.exit(0))
  setTimeout(() => process.exit(1), 5000).unref()
}

process.on('SIGINT', () => shutdown('SIGINT'))
process.on('SIGTERM', () => shutdown('SIGTERM'))
