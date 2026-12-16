import { useState } from 'react'
import { avatarsApi } from '../api'
import { StatusBadge } from './StatusBadge'
import type { AvatarAction } from '../hooks/useAvatars'
import type { AvatarPack, AvatarStatus } from '../types'

const labels: Record<AvatarStatus, string> = {
  bundled: 'fourni', installed: 'installé', updateAvailable: 'mise à jour', notInstalled: 'disponible', unsupported: 'non supporté',
}
const tones: Record<AvatarStatus, 'danger' | 'healthy' | 'muted' | 'pending'> = {
  bundled: 'healthy', installed: 'healthy', updateAvailable: 'pending', notInstalled: 'muted', unsupported: 'muted',
}

function versionLine(pack: AvatarPack): string {
  if (pack.status === 'updateAvailable') return `v${pack.version} → v${pack.catalogVersion}`
  return `v${pack.version}`
}

function unsupportedNote(pack: AvatarPack): string {
  return pack.unsupportedReason === 'procedural'
    ? 'Avatar procédural (dessiné par le code de l’application) : il ne peut pas s’afficher sur l’écran LCD du boîtier.'
    : 'Ce format d’avatar demande un logiciel plus récent sur le boîtier.'
}

interface AvatarCardProps {
  pack: AvatarPack
  canChange: boolean
  pending: AvatarAction | null
  onInstall: (id: string) => void
  onRemove: (id: string) => void
  onUse: (id: string) => void
}

/** One avatar of the list: preview, identity, status and the actions the status allows. */
export function AvatarCard({ pack, canChange, pending, onInstall, onRemove, onUse }: AvatarCardProps) {
  const [previewFailed, setPreviewFailed] = useState(false)
  const [confirmRemove, setConfirmRemove] = useState(false)
  const busy = pending !== null
  const working = pending !== null && pending.kind !== 'check' && pending.id === pack.id
  const disabled = busy || !canChange
  return <article className={`avatar-card${pack.active ? ' is-active' : ''}`} aria-labelledby={`avatar-${pack.id}`} aria-busy={working}>
    <div className="avatar-card__preview">
      {pack.hasPreview && !previewFailed
        ? <img src={avatarsApi.previewUrl(pack.id, pack.version)} alt={`Aperçu de l’avatar ${pack.name}`} width={160} height={120} loading="lazy" onError={() => setPreviewFailed(true)} />
        : <span role="img" aria-label={`Pas d’aperçu pour ${pack.name}`}>PAS D’APERÇU</span>}
    </div>
    <div className="avatar-card__body">
      <div className="avatar-card__title">
        <h2 id={`avatar-${pack.id}`}>{pack.name}</h2>
        <StatusBadge label={labels[pack.status]} tone={tones[pack.status]} />
        {pack.active ? <StatusBadge label="actif sur l’écran" tone="healthy" /> : null}
      </div>
      <p className="avatar-card__meta">{versionLine(pack)} · {pack.id}</p>
      {pack.description ? <p className="avatar-card__text">{pack.description}</p> : null}
      {pack.status === 'unsupported' ? <p className="avatar-card__note">{unsupportedNote(pack)}</p> : null}
      <div className="action-row avatar-card__actions">
        {pack.selectable && !pack.active ? <button type="button" className="button button--primary" disabled={disabled} aria-label={`Utiliser ${pack.name} sur l’écran`} onClick={() => onUse(pack.id)}>UTILISER</button> : null}
        {pack.installable ? <button type="button" className="button button--primary" disabled={disabled} aria-label={`${pack.status === 'updateAvailable' ? 'Mettre à jour' : 'Installer'} ${pack.name}`} onClick={() => onInstall(pack.id)}>{pack.status === 'updateAvailable' ? 'METTRE À JOUR' : 'INSTALLER'}</button> : null}
        {pack.removable && !confirmRemove ? <button type="button" className="button" disabled={disabled} aria-label={`Supprimer ${pack.name}`} onClick={() => setConfirmRemove(true)}>SUPPRIMER</button> : null}
        {pack.removable && confirmRemove ? <>
          <button type="button" className="button" disabled={disabled} aria-label={`Confirmer la suppression de ${pack.name}`} onClick={() => { setConfirmRemove(false); onRemove(pack.id) }}>CONFIRMER ?</button>
          <button type="button" className="button" onClick={() => setConfirmRemove(false)}>ANNULER</button>
        </> : null}
        {working ? <span className="action-message" role="status">Opération en cours…</span> : null}
      </div>
    </div>
  </article>
}
