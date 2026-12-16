import type { IncomingMessage, ServerResponse } from 'node:http'
import { DEFAULT_AVATAR } from './avatar-constants.js'
import { AvatarError } from './avatar-errors.js'
import type { AvatarService, AvatarsView } from './avatar-service.js'
import type { SettingsStore } from './settings.js'

/** What the avatar routes need from the HTTP server (kept as an interface so the server file stays small and the routes testable). */
export interface AvatarRouteContext {
  request: IncomingMessage
  response: ServerResponse
  url: URL
  method: string
  service: AvatarService
  settings: SettingsStore
  /** Applies the settings-mutation protection (configured, signed-in browser session, same origin); answers the refusal itself and returns false. */
  authorize: (request: IncomingMessage, response: ServerResponse) => boolean
  json: (response: ServerResponse, status: number, body: unknown) => void
  readJson: (request: IncomingMessage) => Promise<unknown>
}

const idPattern = /^[a-z][a-z0-9_]{1,31}$/

async function currentView(context: AvatarRouteContext): Promise<AvatarsView> {
  return context.service.view((await context.settings.get()).avatar)
}

function sendPreview(response: ServerResponse, bytes: Buffer | null): void {
  if (!bytes) { response.writeHead(404, { 'content-length': 0, 'cache-control': 'no-store' }); response.end(); return }
  response.writeHead(200, {
    'content-type': 'image/png', 'content-length': bytes.length, 'cache-control': 'private, max-age=300',
    'content-security-policy': "default-src 'none'", 'x-content-type-options': 'nosniff',
  })
  response.end(bytes)
}

async function mutate(context: AvatarRouteContext, action: () => Promise<void>): Promise<void> {
  try {
    await action()
    context.json(context.response, 200, await currentView(context))
  } catch (error) {
    if (!(error instanceof AvatarError)) throw error
    context.json(context.response, error.status, { error: error.message, code: error.code })
  }
}

/**
 * Avatar routes. Reading (`GET /api/avatars`, previews) is open like the other
 * cockpit pages. Every mutation lives under `/api/settings/avatars`: the
 * settings session cookie is scoped to `/api/settings`, so it reaches only
 * there, and the screen's loopback listener (exactly `/api/settings`) cannot.
 * Returns false when the request is not an avatar route.
 */
export async function handleAvatarRoute(context: AvatarRouteContext): Promise<boolean> {
  const { method, url, request, response, service } = context
  if (method === 'GET' && url.pathname === '/api/avatars') { context.json(response, 200, await currentView(context)); return true }
  const preview = url.pathname.match(/^\/api\/avatars\/([a-z][a-z0-9_]{1,31})\/preview$/)
  if (method === 'GET' && preview?.[1]) { sendPreview(response, await service.preview(preview[1])); return true }

  const route = url.pathname.match(/^\/api\/settings\/avatars(?:\/([^/]+))?$/)
  if (!route) return false
  const target = route[1]
  const isCheck = method === 'POST' && target === 'check'
  const isInstall = method === 'POST' && target === 'install'
  const isRemove = method === 'DELETE' && target !== undefined
  if (!isCheck && !isInstall && !isRemove) { context.json(response, 404, { error: 'route not found' }); return true }
  if (!context.authorize(request, response)) return true
  if (isCheck) await mutate(context, async () => { await service.check() })
  else if (isInstall) {
    const body = await context.readJson(request) as { id?: unknown } | null
    if (typeof body?.id !== 'string' || !idPattern.test(body.id)) { context.json(response, 400, { error: new AvatarError('invalid-request').message, code: 'invalid-request' }); return true }
    const id = body.id
    await mutate(context, async () => { await service.install(id) })
  } else {
    if (!target || !idPattern.test(target)) { context.json(response, 400, { error: new AvatarError('invalid-request').message, code: 'invalid-request' }); return true }
    await mutate(context, async () => {
      await service.remove(target)
      // The removed pack was the choice: go back to the default rather than leave the screen on a missing id.
      const stillThere = (await service.selectableIds()).includes(target)
      if (!stillThere && (await context.settings.get()).avatar === target) await context.settings.patch({ avatar: DEFAULT_AVATAR })
    })
  }
  return true
}
