import { AvatarError } from './avatar-errors.js'

/** Network limits of the avatar catalogue (docs/AVATAR_CATALOG.md sections 4 and 5; docs/SECURITY.md). */
export const FETCH_LIMITS = {
  indexBytes: 256 << 10, signatureBytes: 1024, archiveBytes: 2 << 20, previewBytes: 256 << 10,
  timeoutMs: 10_000, maxRedirects: 5,
} as const

const loopbackHosts = new Set(['127.0.0.1', 'localhost', '[::1]'])

export interface FetchOptions {
  maxBytes: number
  /** Accept plain http on a loopback host (tests and demos only; NODI_AVATAR_ALLOW_INSECURE_URL=1). */
  allowInsecure?: boolean
  timeoutMs?: number
  fetchImpl?: typeof fetch
}

/** HTTPS only; plain http solely on a loopback host and only when explicitly allowed. */
export function checkUrl(url: URL, allowInsecure: boolean): void {
  if (url.protocol === 'https:') return
  if (url.protocol === 'http:' && allowInsecure && loopbackHosts.has(url.hostname)) return
  throw new AvatarError('insecure-url', url.protocol === 'http:' ? 'http' : url.protocol)
}

function classify(error: unknown): AvatarError {
  if (error instanceof AvatarError) return error
  const name = (error as { name?: string } | null)?.name
  return name === 'TimeoutError' || name === 'AbortError' ? new AvatarError('timeout') : new AvatarError('offline')
}

async function readCapped(response: Response, maxBytes: number): Promise<Buffer> {
  const declared = Number(response.headers.get('content-length') ?? '0')
  if (declared > maxBytes) { await response.body?.cancel(); throw new AvatarError('too-large', `${declared} > ${maxBytes}`) }
  const reader = response.body?.getReader()
  if (!reader) return Buffer.alloc(0)
  const chunks: Buffer[] = []
  let total = 0
  for (;;) {
    const { done, value } = await reader.read()
    if (done) break
    total += value.length
    if (total > maxBytes) { await reader.cancel(); throw new AvatarError('too-large', `> ${maxBytes}`) }
    chunks.push(Buffer.from(value))
  }
  return Buffer.concat(chunks, total)
}

/**
 * GETs `start`, following at most FETCH_LIMITS.maxRedirects redirects that all
 * pass `checkUrl`, and returns the body if it fits `maxBytes`. The size is
 * enforced while streaming, whatever the server declares. One timeout covers
 * the whole exchange, body included.
 */
export async function fetchLimited(start: URL, options: FetchOptions): Promise<Buffer> {
  const allowInsecure = options.allowInsecure ?? false
  const doFetch = options.fetchImpl ?? fetch
  const signal = AbortSignal.timeout(options.timeoutMs ?? FETCH_LIMITS.timeoutMs)
  let url = start
  try {
    for (let hop = 0; hop <= FETCH_LIMITS.maxRedirects; hop += 1) {
      checkUrl(url, allowInsecure)
      const response = await doFetch(url, { redirect: 'manual', signal, headers: { accept: '*/*' } })
      if (response.status >= 300 && response.status < 400) {
        await response.body?.cancel()
        const location = response.headers.get('location')
        if (!location) throw new AvatarError('redirect', 'no Location')
        try { url = new URL(location, url) } catch { throw new AvatarError('redirect', 'bad Location') }
        try { checkUrl(url, allowInsecure) } catch { throw new AvatarError('redirect', 'not HTTPS') }
        continue
      }
      if (!response.ok) { await response.body?.cancel(); throw new AvatarError('http', `status ${response.status}`) }
      return await readCapped(response, options.maxBytes)
    }
    throw new AvatarError('redirect', `more than ${FETCH_LIMITS.maxRedirects} redirects`)
  } catch (error) {
    throw classify(error)
  }
}
