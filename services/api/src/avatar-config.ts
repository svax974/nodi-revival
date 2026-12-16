import { resolve } from 'node:path'
import { CatalogClient, loadTrustedKeys } from './avatar-catalog.js'
import { loadManifestChecker } from './avatar-manifest.js'
import { AvatarService } from './avatar-service.js'

/** Where the catalogue lives unless NODI_AVATAR_CATALOG_URL says otherwise (docs/AVATAR_CATALOG.md section 1). */
export const DEFAULT_CATALOG_URL = 'https://github.com/svax974/avatar-packs-releases/releases/latest/download/'

/**
 * Builds the avatar service from the environment. `engineRoot` is the screen
 * agent's `avatar/` directory: its `standard/` (schema, trusted keys) and
 * `packs/` (bundled packs) are stamped copies of the canonical standard, read
 * in place in development and copied into the API image by its Dockerfile at the
 * same relative path.
 */
export function avatarServiceFromEnv(env: NodeJS.ProcessEnv, engineRoot: string, defaultDirectory: string, log: (message: string) => void): AvatarService {
  const standard = resolve(engineRoot, 'standard')
  // Demo and test escape hatch: a catalogue signed with another key needs another trust root.
  // The operator owns the environment, so this widens nothing, but it is logged.
  const trustedKeys = env.NODI_AVATAR_TRUSTED_KEYS || resolve(standard, 'trusted-keys.json')
  if (env.NODI_AVATAR_TRUSTED_KEYS) log(`avatar catalogue: trusted keys overridden by NODI_AVATAR_TRUSTED_KEYS`)
  return new AvatarService({
    directory: env.NODI_AVATAR_DIR || defaultDirectory,
    bundledDirectory: resolve(engineRoot, 'packs'),
    checker: loadManifestChecker(resolve(standard, 'avatar-pack.schema.json')),
    keys: loadTrustedKeys(trustedKeys),
    client: new CatalogClient({ baseUrl: env.NODI_AVATAR_CATALOG_URL || DEFAULT_CATALOG_URL, allowInsecure: env.NODI_AVATAR_ALLOW_INSECURE_URL === '1' }),
    log,
  })
}
