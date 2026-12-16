import { useEffect, useState } from 'react'
import { useNodiData } from './hooks/useNodiData'
import { Cockpit } from './screens/Cockpit'
import { ScreenView } from './screens/ScreenView'
import { Sdk } from './screens/Sdk'
import { Store } from './screens/Store'
import { SettingsView } from './screens/Settings'
import { LoraView } from './screens/Lora'
import { AvatarsView } from './screens/Avatars'

type Route = 'cockpit' | 'screen' | 'sdk' | 'store' | 'settings' | 'avatars' | 'lora'
const demo = import.meta.env.DEV && import.meta.env.VITE_NODI_EMULATOR === 'true'

function routeFromLocation(): Route {
  if (window.location.pathname === '/lora') return 'lora'
  if (window.location.pathname.startsWith('/settings')) return 'settings'
  if (window.location.pathname.startsWith('/avatars')) return 'avatars'
  if (window.location.pathname.startsWith('/store')) return 'store'
  if (window.location.pathname.startsWith('/sdk')) return 'sdk'
  if (window.location.pathname.startsWith('/screen')) return 'screen'
  return 'cockpit'
}

export function App() {
  const [route, setRoute] = useState<Route>(routeFromLocation)
  const { catalog, error, loading, refresh, status } = useNodiData()

  useEffect(() => {
    const update = () => setRoute(routeFromLocation())
    window.addEventListener('popstate', update)
    return () => window.removeEventListener('popstate', update)
  }, [])

  function navigate(next: Route) {
    const path = next === 'cockpit' ? '/' : `/${next}`
    window.history.pushState({}, '', path)
    setRoute(next)
  }

  if (route !== 'settings' && route !== 'avatars' && loading && (!status || !catalog)) {
    return <main className="boot-state"><span>&gt; boot nodi-revival</span><strong>Lecture des services locaux…</strong><div className="boot-cursor" /></main>
  }

  if (route !== 'settings' && route !== 'avatars' && (!status || !catalog)) {
    return <main className="boot-state boot-state--error"><span>&gt; api unavailable</span><strong>Le cockpit ne peut pas lire le boîtier.</strong><p>{error}</p><button className="button" type="button" onClick={() => void refresh()}>RÉESSAYER</button></main>
  }

  if (route === 'screen' && catalog && status) return <ScreenView catalog={catalog} status={status} />

  return (
    <div className="app-shell">
      <header className="topbar">
        <button type="button" className="wordmark" onClick={() => navigate('cockpit')}><span>NOD-I</span><small>REVIVAL / MVP 0.1</small></button>
        <nav aria-label="Navigation principale">
          <button type="button" className={route === 'cockpit' ? 'is-active' : ''} onClick={() => navigate('cockpit')}>01 COCKPIT</button>
          <button type="button" className={route === 'store' ? 'is-active' : ''} onClick={() => navigate('store')}>02 STORE</button>
          <button type="button" className={route === 'sdk' ? 'is-active' : ''} onClick={() => navigate('sdk')}>03 SDK</button>
          <button type="button" className={route === 'settings' ? 'is-active' : ''} onClick={() => navigate('settings')}>04 RÉGLAGES</button>
          <button type="button" className={route === 'avatars' ? 'is-active' : ''} onClick={() => navigate('avatars')}>05 AVATARS</button>
          {status?.lora ? <button type="button" className={route === 'lora' ? 'is-active' : ''} onClick={() => navigate('lora')}>RADIO LORA</button> : null}
        </nav>
        <div className="live-state"><span className={error ? 'live-dot live-dot--warning' : 'live-dot'} />{error ? 'PARTIEL' : demo ? 'MODE DÉMO' : 'LOCAL / LIVE'}</div>
      </header>
      {error ? <div className="stale-banner" role="status">Certaines données sont indisponibles. Dernier état valide conservé. <button type="button" onClick={() => void refresh()}>Réessayer</button></div> : null}
      {route === 'cockpit' && status ? <Cockpit status={status} /> : null}
      {route === 'store' && catalog ? <Store catalog={catalog} onRefresh={refresh} /> : null}
      {route === 'lora' ? <LoraView /> : null}
      {route === 'sdk' ? <Sdk onRefresh={refresh} /> : null}
      {route === 'settings' ? <SettingsView status={status} onStatusRefresh={refresh} /> : null}
      {route === 'avatars' ? <AvatarsView /> : null}
      <footer className="footer-line"><span>HOST={status?.device.hostname ?? 'n/a'}</span><span>UPDATED={status ? new Date(status.generatedAt).toLocaleTimeString('fr-FR') : 'n/a'}</span><a href="/screen">SCREEN_320×240 ↗</a></footer>
    </div>
  )
}
