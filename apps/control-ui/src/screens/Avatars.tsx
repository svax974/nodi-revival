import { AvatarCard } from '../components/AvatarCard'
import { SettingsLogin } from '../components/SettingsLogin'
import { StatusBadge } from '../components/StatusBadge'
import { useAvatars } from '../hooks/useAvatars'
import { canUseSettings } from '../lib/settingsAccess'

function checkedAt(value: string | null): string {
  return value ? new Date(value).toLocaleString('fr-FR') : 'jamais'
}

/** Avatars of the LCD: bundled and installed packs, the signed catalogue, and the choice of the one shown. */
export function AvatarsView() {
  const avatars = useAvatars()
  const { data, session, pending, message } = avatars
  const canChange = session === 'ready'
  const checking = pending?.kind === 'check'
  return <main className="avatars-layout">
    <section className="panel avatars-panel" aria-labelledby="avatars-title">
      <div className="panel__heading">
        <div><span className="section-index">ÉCRAN / AVATARS</span><h1 id="avatars-title">Avatars de l’écran</h1></div>
        <button type="button" className="button" disabled={pending !== null || !canChange} onClick={() => void avatars.check()}>{checking ? 'VÉRIFICATION…' : 'VÉRIFIER LES MISES À JOUR'}</button>
      </div>
      {data ? <p className="avatars-checked" role="status">
        Dernière vérification : <strong>{checkedAt(data.catalogue.lastCheckAt)}</strong>
        {data.catalogue.error ? <> · <StatusBadge label="catalogue refusé" tone="danger" /></> : null}
      </p> : null}
      {session === 'login' ? <SettingsLogin intro="Identifiez-vous (mot de passe des réglages) pour installer, mettre à jour, supprimer ou choisir un avatar." pending={pending !== null} onLogin={(password) => void avatars.login(password)} /> : null}
      {session === 'unavailable' ? <p className="settings-note" role="status">{canUseSettings
        ? 'Les réglages protégés ne sont pas configurés sur ce boîtier : la liste est consultable, mais aucune modification n’est possible.'
        : 'Ouvrez le cockpit à son adresse HTTPS pour modifier les avatars. La liste reste consultable.'}</p> : null}
      {data?.catalogue.error ? <p className="settings-error" role="alert">{data.catalogue.error.message}</p> : null}
      {message ? <p className="settings-error" role="alert">{message}</p> : null}
      {avatars.loadError && !data ? <div className="empty-state" role="alert"><strong>Liste indisponible</strong><span>{avatars.loadError}</span><button className="button" type="button" onClick={() => void avatars.reload()}>RÉESSAYER</button></div> : null}
      {!data && !avatars.loadError ? <p className="settings-note" role="status">Lecture des avatars…</p> : null}
      {data && data.packs.length === 0 ? <div className="empty-state"><strong>Aucun avatar</strong><span>Vérifiez les mises à jour pour lire le catalogue.</span></div> : null}
      {data ? <div className="avatar-grid">
        {data.packs.map((pack) => <AvatarCard key={pack.id} pack={pack} canChange={canChange} pending={pending} onInstall={(id) => void avatars.install(id)} onRemove={(id) => void avatars.remove(id)} onUse={(id) => void avatars.use(id)} />)}
      </div> : null}
      <p className="panel-note">Le catalogue est signé : une signature invalide ou un catalogue plus ancien que le dernier consulté est refusé en entier. Rien n’est installé sans votre action.</p>
    </section>
  </main>
}
