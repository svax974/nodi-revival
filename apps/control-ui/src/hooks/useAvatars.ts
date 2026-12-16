import { useCallback, useEffect, useRef, useState } from 'react'
import { api, ApiError, avatarsApi } from '../api'
import { canUseSettings } from '../lib/settingsAccess'
import type { AvatarsPayload } from '../types'

export type AvatarSession = 'loading' | 'login' | 'ready' | 'unavailable'
export type AvatarAction = { kind: 'check' } | { kind: 'install' | 'remove' | 'use'; id: string }

function describe(error: unknown): string {
  return error instanceof Error ? error.message : 'Une erreur est survenue.'
}

/**
 * State of the Avatars screen. Reading the list is open; every change goes
 * through the settings session, which is probed with the same `GET /api/settings`
 * the Settings screen uses (401 = sign in, 403/503 = not available here).
 */
export function useAvatars() {
  const [data, setData] = useState<AvatarsPayload | null>(null)
  const [loadError, setLoadError] = useState<string | null>(null)
  const [session, setSession] = useState<AvatarSession>('loading')
  const [pending, setPending] = useState<AvatarAction | null>(null)
  const [message, setMessage] = useState<string | null>(null)
  const busy = useRef(false)

  const load = useCallback(async () => {
    try { setData(await avatarsApi.list()); setLoadError(null) } catch (error) { setLoadError(describe(error)) }
  }, [])

  const probe = useCallback(async () => {
    if (!canUseSettings) { setSession('unavailable'); return }
    try { await api.settings(); setSession('ready') } catch (error) {
      setSession(error instanceof ApiError && error.status === 401 ? 'login' : 'unavailable')
    }
  }, [])

  useEffect(() => { void load(); void probe() }, [load, probe])

  const run = useCallback(async (action: AvatarAction, work: () => Promise<void>) => {
    if (busy.current) return
    busy.current = true; setPending(action); setMessage(null)
    try { await work() } catch (error) {
      if (error instanceof ApiError && error.status === 401) { setSession('login'); setMessage('Session expirée : identifiez-vous de nouveau.') }
      else setMessage(describe(error))
      await load()
    } finally { busy.current = false; setPending(null) }
  }, [load])

  return {
    data, loadError, session, pending, message,
    reload: load,
    login: (password: string) => void run({ kind: 'check' }, async () => { await api.login(password); await probe() }).then(() => undefined),
    check: () => run({ kind: 'check' }, async () => setData(await avatarsApi.check())),
    install: (id: string) => run({ kind: 'install', id }, async () => setData(await avatarsApi.install(id))),
    remove: (id: string) => run({ kind: 'remove', id }, async () => setData(await avatarsApi.remove(id))),
    use: (id: string) => run({ kind: 'use', id }, async () => { await api.updateSettings({ avatar: id }); await load() }),
  }
}
