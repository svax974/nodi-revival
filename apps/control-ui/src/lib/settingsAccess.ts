/**
 * The settings session only works on the cockpit's HTTPS address (or the local
 * demo over http://127.0.0.1): the cookie is `Secure` and the API checks the
 * origin. Shared by the Settings and Avatars screens.
 */
const localDemo = import.meta.env.DEV && import.meta.env.VITE_NODI_EMULATOR === 'true' &&
  window.location.hostname === '127.0.0.1'

export const canUseSettings = window.location.protocol === 'https:' || localDemo
