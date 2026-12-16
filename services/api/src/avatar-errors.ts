/**
 * Typed failures of the avatar catalogue. `code` is stable (the UI and the logs
 * key on it); `message` is the French sentence the cockpit shows; `status` is
 * the HTTP status the API answers with.
 */
export type AvatarErrorCode =
  | 'offline' | 'timeout' | 'http' | 'insecure-url' | 'redirect' | 'too-large'
  | 'unknown-key' | 'signature' | 'schema' | 'rollback' | 'malformed'
  | 'checksum' | 'archive' | 'manifest' | 'needs-newer-software' | 'unsupported'
  | 'not-newer' | 'not-found' | 'bundled' | 'busy' | 'invalid-request' | 'io'

const messages: Record<AvatarErrorCode, string> = {
  offline: 'Le catalogue est injoignable (pas de connexion Internet ?).',
  timeout: 'Le catalogue ne répond pas (délai dépassé).',
  http: 'Le catalogue a répondu par une erreur.',
  'insecure-url': 'L’adresse du catalogue doit être en HTTPS.',
  redirect: 'Le catalogue a redirigé vers une adresse refusée.',
  'too-large': 'Un fichier du catalogue dépasse la taille autorisée.',
  'unknown-key': 'Le catalogue est signé par une clé inconnue de ce boîtier.',
  signature: 'La signature du catalogue est refusée : rien n’est affiché ni installé.',
  schema: 'Ce catalogue demande un logiciel plus récent sur le boîtier.',
  rollback: 'Ce catalogue est plus ancien que le dernier consulté : refusé.',
  malformed: 'Le catalogue est mal formé.',
  checksum: 'L’archive ne correspond pas au catalogue (taille ou empreinte) : refusée.',
  archive: 'L’archive de l’avatar est refusée.',
  manifest: 'Le contenu de l’avatar est invalide.',
  'needs-newer-software': 'Cet avatar demande un logiciel plus récent sur le boîtier.',
  unsupported: 'Cet avatar n’est pas pris en charge par l’écran LCD.',
  'not-newer': 'Cette version n’est pas plus récente que celle déjà disponible.',
  'not-found': 'Avatar introuvable.',
  bundled: 'Cet avatar est fourni avec le boîtier et ne peut pas être supprimé.',
  busy: 'Une opération sur les avatars est déjà en cours.',
  'invalid-request': 'Requête invalide.',
  io: 'Erreur d’écriture dans le dossier des avatars.',
}

const statuses: Partial<Record<AvatarErrorCode, number>> = {
  offline: 502, timeout: 504, http: 502, redirect: 502, 'too-large': 502, 'unknown-key': 502, signature: 502,
  schema: 502, rollback: 502, malformed: 502, checksum: 502, archive: 502, manifest: 502,
  'insecure-url': 503, 'needs-newer-software': 422, unsupported: 422, 'not-newer': 409,
  'not-found': 404, bundled: 409, busy: 409, io: 500,
}

export class AvatarError extends Error {
  readonly status: number
  constructor(readonly code: AvatarErrorCode, readonly detail = '') {
    super(detail ? `${messages[code]} (${detail})` : messages[code])
    this.name = 'AvatarError'
    this.status = statuses[code] ?? 400
  }
}

export function isAvatarError(value: unknown): value is AvatarError {
  return value instanceof AvatarError
}
