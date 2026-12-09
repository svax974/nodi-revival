import { useCallback, useEffect, useRef, useState } from 'react'
import { api, ApiError } from '../api'
import type { Settings, StatusPayload } from '../types'

type EditableSettings = Pick<Settings, 'sleepMinutes' | 'homePage' | 'minerEnabled'>

const localDemo = import.meta.env.DEV && import.meta.env.VITE_NODI_EMULATOR === 'true' &&
  window.location.hostname === '127.0.0.1'
const canUseSettings = window.location.protocol === 'https:' || localDemo

export function SettingsView({ status, onStatusRefresh }: { status: StatusPayload | null; onStatusRefresh: () => Promise<void> }) {
  const [settings, setSettings] = useState<Settings | null>(null)
  const [password, setPassword] = useState('')
  const [auth, setAuth] = useState<'loading' | 'login' | 'ready' | 'unavailable'>('loading')
  const [message, setMessage] = useState('')
  const [pending, setPending] = useState(false)
  const generation = useRef(0)
  const busy = useRef(false)
  const authRef = useRef(auth)
  authRef.current = auth
  const reading = useRef(false)

  const failure = useCallback((error: unknown) => {
    const text = error instanceof Error ? error.message : 'Une erreur est survenue.'
    setMessage(text)
    if (error instanceof ApiError && error.status === 401) { setSettings(null); setAuth('login') }
    else if (authRef.current === 'loading' || (error instanceof ApiError && (error.status === 403 || error.status === 503))) {
      setSettings(null); setAuth('unavailable')
    }
  }, [])

  const refresh = useCallback(async () => {
    if (busy.current || reading.current) return
    if (!canUseSettings) {
      setAuth('unavailable')
      setMessage('Ouvrez le cockpit à son adresse HTTPS pour accéder aux réglages.')
      return
    }
    reading.current = true
    const version = generation.current
    try {
      const value = await api.settings()
      if (version !== generation.current) return
      setSettings(value); setAuth('ready'); setMessage('')
    } catch (error) {
      if (version === generation.current) {
        if (error instanceof ApiError && error.status === 401) {
          setSettings(null); setAuth('login'); setMessage('')
        } else failure(error)
      }
    } finally { reading.current = false }
  }, [failure])

  useEffect(() => {
    const onVisibility = () => { if (!document.hidden && (authRef.current === 'loading' || authRef.current === 'ready')) void refresh() }
    if (!document.hidden) void refresh()
    const timer = window.setInterval(() => { if (!document.hidden && authRef.current === 'ready') void refresh() }, 10_000)
    document.addEventListener('visibilitychange', onVisibility)
    return () => { generation.current += 1; window.clearInterval(timer); document.removeEventListener('visibilitychange', onVisibility) }
  }, [refresh])

  async function run(action: () => Promise<void>) {
    if (busy.current) return
    busy.current = true; generation.current += 1; setPending(true); setMessage('')
    try { await action() } catch (error) { failure(error) }
    finally { busy.current = false; setPending(false) }
  }

  function save(patch: Partial<EditableSettings>) {
    void run(async () => { const value = await api.updateSettings(patch); setSettings(value); setAuth('ready'); void onStatusRefresh() })
  }

  function login(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault()
    void run(async () => { await api.login(password); setPassword(''); const value = await api.settings(); setSettings(value); setAuth('ready') })
  }

  function logout() {
    void run(async () => { await api.logout(); setSettings(null); setPassword(''); setAuth('login') })
  }

  return <main className="settings-layout">
    <section className="settings-panel panel" aria-labelledby="settings-title">
      <div className="panel__heading"><h1 id="settings-title">Réglages du boîtier</h1>{auth === 'ready' ? <button className="button" type="button" disabled={pending} onClick={logout}>DÉCONNEXION</button> : null}</div>
      {auth === 'loading' ? <p className="settings-note" role="status">Lecture des réglages…</p> : null}
      {auth === 'login' ? <form className="settings-login" onSubmit={login}>
        <p>Identifiez-vous pour modifier la configuration du boîtier.</p>
        <label className="field"><span>MOT DE PASSE</span><input type="password" autoComplete="current-password" value={password} onChange={(event) => setPassword(event.target.value)} required /></label>
        <button className="button button--primary" type="submit" disabled={pending}>{pending ? 'CONNEXION…' : 'SE CONNECTER'}</button>
      </form> : null}
      {auth === 'unavailable' && canUseSettings ? <button className="button" type="button" disabled={pending} onClick={() => void refresh()}>RÉESSAYER</button> : null}
      {settings && auth === 'ready' ? <div className="settings-rows">
        <div className="settings-row"><div><h2>Mise en veille</h2><p>Délai avant extinction de l’écran. « Jamais » laisse l’écran allumé.</p></div><div className="stepper" aria-label="Délai de mise en veille"><button type="button" aria-label="Réduire le délai" disabled={pending || settings.sleepMinutes <= 0} onClick={() => save({ sleepMinutes: settings.sleepMinutes - 1 })}>−</button><output aria-live="polite">{settings.sleepMinutes === 0 ? 'JAMAIS' : `${settings.sleepMinutes} MIN`}</output><button type="button" aria-label="Augmenter le délai" disabled={pending || settings.sleepMinutes >= 60} onClick={() => save({ sleepMinutes: settings.sleepMinutes + 1 })}>+</button></div></div>
        <div className="settings-row"><div><h2>Page d’accueil</h2><p>Vue affichée au démarrage de l’agent d’écran.</p></div><label className="settings-select"><span className="sr-only">Page d’accueil de l’écran</span><select value={settings.homePage} disabled={pending} onChange={(event) => save({ homePage: event.target.value as Settings['homePage'] })}><option value="bitcoin">BITCOIN</option><option value="miner">MINEUR</option></select></label></div>
        <div className="settings-row"><div><h2>Mineur SHA-256d</h2><p>Autorisation souhaitée : {settings.minerEnabled ? 'activée' : 'désactivée'}. {settings.minerAvailable ? 'Mineur disponible.' : 'Mineur non disponible sur ce boîtier.'}</p><p>État effectif : <strong>{status?.miner.status ?? 'indisponible'}</strong>{status?.miner.message ? ` — ${status.miner.message}` : ''}</p></div><button type="button" className={`settings-switch ${settings.minerEnabled ? 'is-on' : ''}`} role="switch" aria-checked={settings.minerEnabled} aria-label="Autoriser le mineur" disabled={pending || (!settings.minerAvailable && !settings.minerEnabled)} onClick={() => save({ minerEnabled: !settings.minerEnabled })}><span aria-hidden="true" />{settings.minerEnabled ? 'ON' : 'OFF'}</button></div>
      </div> : null}
      {pending ? <p className="settings-note" role="status">Opération en cours…</p> : null}
      {message ? <p className="settings-error" role="alert">{message}</p> : null}
    </section>
  </main>
}
