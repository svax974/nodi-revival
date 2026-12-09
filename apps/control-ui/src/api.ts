import type { AppManifest } from '@nodi/sdk'
import type { CatalogApp, CatalogPayload, Settings, StatusPayload } from './types'

export class ApiError extends Error {
  constructor(message: string, public readonly status: number) { super(message) }
}

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const response = await fetch(path, {
    ...init,
    headers: { 'content-type': 'application/json', ...init?.headers },
  })
  const payload = await response.json().catch(() => ({})) as T & { error?: string }
  if (!response.ok) throw new ApiError(payload.error ?? `HTTP ${response.status}`, response.status)
  return payload
}

export const api = {
  settings: () => request<Settings>('/api/settings'),
  updateSettings: (settings: Partial<Pick<Settings, 'sleepMinutes' | 'homePage' | 'minerEnabled'>>) =>
    request<Settings>('/api/settings', { method: 'PATCH', body: JSON.stringify(settings) }),
  login: (password: string) => request<unknown>('/api/settings/login', { method: 'POST', body: JSON.stringify({ password }) }),
  logout: () => request<unknown>('/api/settings/logout', { method: 'POST' }),
  status: () => request<StatusPayload>('/api/status'),
  apps: () => request<CatalogPayload>('/api/apps'),
  vote: (appId: string, voterId: string, choice: 'approve' | 'reject') =>
    request<CatalogApp>(`/api/apps/${appId}/votes`, {
      method: 'POST', body: JSON.stringify({ voterId, choice }),
    }),
  requestInstall: (appId: string, operatorId: string) =>
    request<CatalogApp>(`/api/apps/${appId}/install-requests`, {
      method: 'POST', body: JSON.stringify({ operatorId }),
    }),
  propose: (manifest: AppManifest | unknown, proposerId: string) =>
    request<CatalogApp>('/api/proposals', {
      method: 'POST', body: JSON.stringify({ manifest, proposerId }),
    }),
}

export type LoraSnapshot = {
  status: { phase: 'ready' | 'syncing' | 'disconnected'; simulated: boolean; nodeId: number | null; nodeCount: number; messageCount: number }
  nodes: Array<{ id: number; name: string }>
  messages: Array<{ id: number; from: number; text: string; channel: number; delivery: string }>
}

export const loraApi = {
  snapshot: (signal: AbortSignal) => request<LoraSnapshot>('/api/lora/snapshot', { signal }),
  send: (input: { text: string; to?: number; channel: number }, signal: AbortSignal) =>
    request<unknown>('/api/lora/messages', { method: 'POST', body: JSON.stringify(input), signal }),
}
