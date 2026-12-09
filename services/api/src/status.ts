import { open, readFile, statfs } from 'node:fs/promises'
import { arch, freemem, hostname, loadavg, totalmem, uptime } from 'node:os'
import type { BitcoinStatus, DeviceStatus, MinerStatus } from './model.js'

function demoEnabled(): boolean {
  return process.env.NODI_DEMO === 'true'
}

export function bitcoinRpcTimeoutMs(value: string | undefined): number {
  const configured = Number(value ?? 15000)
  return Number.isFinite(configured) && configured >= 1000 ? configured : 15000
}

async function bitcoinRpc<T>(method: string): Promise<T> {
  const url = process.env.BITCOIN_RPC_URL ?? 'http://127.0.0.1:8332'
  const user = process.env.BITCOIN_RPC_USER ?? 'nodi'
  const password = process.env.BITCOIN_RPC_PASSWORD ?? ''
  const timeoutMs = bitcoinRpcTimeoutMs(process.env.BITCOIN_RPC_TIMEOUT_MS)
  const controller = new AbortController()
  const timeout = setTimeout(() => controller.abort(), timeoutMs)
  try {
    const response = await fetch(url, {
      method: 'POST',
      headers: {
        authorization: `Basic ${Buffer.from(`${user}:${password}`).toString('base64')}`,
        'content-type': 'application/json',
      },
      body: JSON.stringify({ jsonrpc: '2.0', id: method, method, params: [] }),
      signal: controller.signal,
    })
    if (!response.ok) throw new Error(`RPC HTTP ${response.status}`)
    const payload = await response.json() as { error?: { message?: string }; result?: T }
    if (payload.error) throw new Error(payload.error.message ?? 'Bitcoin RPC error')
    if (payload.result === undefined) throw new Error('Bitcoin RPC returned no result')
    return payload.result
  } finally {
    clearTimeout(timeout)
  }
}

// Keep the last successful snapshot so one slow RPC during validation does not
// make the cockpit and the screen flip to "offline".
let lastGoodBitcoin: { value: BitcoinStatus; at: number } | null = null

function staleWindowMs(): number {
  const configured = Number(process.env.BITCOIN_STALE_MS ?? 300000)
  return Number.isFinite(configured) && configured >= 0 ? configured : 300000
}

/**
 * Pure decision behind the stale fallback: keep the last good snapshot while it
 * is younger than the window, otherwise report the real failure.
 */
export function staleBitcoinSnapshot(
  lastGood: { value: BitcoinStatus; at: number } | null,
  now: number,
  windowMs: number,
  error: string,
): BitcoinStatus | null {
  if (!lastGood || now - lastGood.at > windowMs) return null
  return { ...lastGood.value, stale: true, error }
}

export function resetBitcoinCache(): void {
  lastGoodBitcoin = null
}

export async function getBitcoinStatus(): Promise<BitcoinStatus> {
  if (demoEnabled()) {
    const ready = ['ready', 'thermal'].includes(process.env.NODI_DEMO_SCENARIO ?? '')
    return {
      status: ready ? 'online' : 'syncing', chain: 'main', blocks: ready ? 924110 : 901842,
      headers: 924110, progress: ready ? 100 : 97.42, peers: 12, version: 320100,
      pruned: true, sizeOnDisk: 188_743_680_000,
    }
  }
  try {
    const [chain, network] = await Promise.all([
      bitcoinRpc<{
        chain: string
        blocks: number
        headers: number
        verificationprogress: number
        pruned: boolean
        size_on_disk: number
      }>('getblockchaininfo'),
      bitcoinRpc<{ connections: number; version: number }>('getnetworkinfo'),
    ])
    const progress = Math.max(0, Math.min(100, chain.verificationprogress * 100))
    const value: BitcoinStatus = {
      status: progress >= 99.99 && chain.blocks >= chain.headers ? 'online' : 'syncing',
      chain: chain.chain,
      blocks: chain.blocks,
      headers: chain.headers,
      progress,
      peers: network.connections,
      version: network.version,
      pruned: chain.pruned,
      sizeOnDisk: chain.size_on_disk,
    }
    lastGoodBitcoin = { value, at: Date.now() }
    return value
  } catch (error) {
    const message = error instanceof Error ? error.message : String(error)
    const stale = staleBitcoinSnapshot(lastGoodBitcoin, Date.now(), staleWindowMs(), message)
    if (stale) return stale
    return {
      status: 'offline', chain: 'unknown', blocks: 0, headers: 0, progress: 0,
      peers: 0, version: null, pruned: false, sizeOnDisk: 0,
      error: message,
    }
  }
}

/**
 * Read only the last `maxBytes` of a file. The API used to read the whole
 * miner.log into memory on every poll; on the reference box that was ~18 MB of
 * reads every 10 s even though only the last 128 KB are parsed.
 */
export async function readTail(path: string, maxBytes: number): Promise<string> {
  const handle = await open(path, 'r')
  try {
    const stats = await handle.stat()
    const length = Math.min(stats.size, Math.max(0, maxBytes))
    if (length === 0) return ''
    const buffer = Buffer.alloc(length)
    await handle.read(buffer, 0, length, stats.size - length)
    return buffer.toString('utf8')
  } finally {
    await handle.close()
  }
}

export function parseMinerLog(log: string): { acceptedShares: number; hashRateKh: number } {
  const rates = [...log.matchAll(/(?:thread\s+\d+:\s+)?([0-9]+(?:\.[0-9]+)?)\s+khash\/s/gi)]
  const latestByThread = new Map<string, number>()
  rates.slice(-64).forEach((match, index) => {
    const line = match[0]
    const thread = line.match(/thread\s+(\d+)/i)?.[1] ?? String(index)
    latestByThread.set(thread, Number(match[1] ?? 0))
  })
  const shareMatches = [...log.matchAll(/accepted[^0-9]*(\d+)(?:\/(\d+))?/gi)]
  const lastShare = shareMatches.at(-1)
  return {
    acceptedShares: Number(lastShare?.[1] ?? 0),
    hashRateKh: Math.round([...latestByThread.values()].reduce((sum, rate) => sum + rate, 0) * 100) / 100,
  }
}

export async function getMinerStatus(simulatedEnabled = false): Promise<MinerStatus> {
  if (demoEnabled()) {
    const thermal = process.env.NODI_DEMO_SCENARIO === 'thermal'
    const sync = (process.env.NODI_DEMO_SCENARIO ?? 'sync') === 'sync'
    const status = !simulatedEnabled ? 'disabled' : thermal ? 'thermal-stop' : sync ? 'paused-sync' : 'running'
    const message = {
      disabled: 'Mineur simulé à l’arrêt',
      'thermal-stop': 'Pause thermique simulée',
      'paused-sync': 'En attente de la synchronisation simulée',
      running: 'Mineur simulé en marche',
    }[status]
    return {
      status, enabled: simulatedEnabled, pool: 'demo.local', worker: 'nodi-demo', threads: 1,
      hashRateKh: status === 'running' ? 117.6 : 0, acceptedShares: status === 'running' ? 8 : 0,
      bestDifficulty: 0, temperatureC: thermal ? 79 : 51.8, updatedAt: new Date().toISOString(), message,
    }
  }
  const statePath = process.env.MINER_STATE_PATH ?? './data/miner/state.json'
  const logPath = process.env.MINER_LOG_PATH ?? './data/miner/miner.log'
  try {
    const [stateText, log] = await Promise.all([
      readFile(statePath, 'utf8'),
      readTail(logPath, 128_000).catch(() => ''),
    ])
    const state = JSON.parse(stateText) as Partial<MinerStatus>
    const parsed = parseMinerLog(log)
    return {
      status: state.status ?? 'offline',
      enabled: state.enabled ?? false,
      pool: state.pool ?? '',
      worker: state.worker ?? '',
      threads: state.threads ?? 0,
      hashRateKh: parsed.hashRateKh,
      acceptedShares: parsed.acceptedShares,
      bestDifficulty: state.bestDifficulty ?? 0,
      temperatureC: state.temperatureC ?? null,
      updatedAt: state.updatedAt ?? null,
      message: state.message ?? 'No miner state available',
    }
  } catch (error) {
    if (process.env.MINER_ENABLED !== 'true') {
      return {
        status: 'disabled', enabled: false, pool: '', worker: '', threads: 0,
        hashRateKh: 0, acceptedShares: 0, bestDifficulty: 0, temperatureC: null,
        updatedAt: null, message: 'Mineur désactivé par défaut',
      }
    }
    return {
      status: 'offline', enabled: false, pool: '', worker: '', threads: 0,
      hashRateKh: 0, acceptedShares: 0, bestDifficulty: 0, temperatureC: null,
      updatedAt: null, message: error instanceof Error ? error.message : String(error),
    }
  }
}

async function readTemperature(): Promise<number | null> {
  const path = process.env.HOST_THERMAL_PATH ?? '/sys/class/thermal/thermal_zone0/temp'
  try {
    const raw = Number((await readFile(path, 'utf8')).trim())
    return Number.isFinite(raw) ? Math.round((raw > 1000 ? raw / 1000 : raw) * 10) / 10 : null
  } catch {
    return null
  }
}

/**
 * Linux reports MemFree (cache excluded) through os.freemem(), which makes the
 * cockpit look almost full. MemAvailable is the number that reflects pressure.
 */
export function parseMeminfo(text: string): { totalBytes: number; availableBytes: number } | null {
  const totalKb = Number(text.match(/^MemTotal:\s+(\d+)\s+kB/m)?.[1])
  const availableKb = Number(text.match(/^MemAvailable:\s+(\d+)\s+kB/m)?.[1])
  if (!Number.isFinite(totalKb) || !Number.isFinite(availableKb) || totalKb <= 0 || availableKb <= 0) {
    return null
  }
  return { totalBytes: totalKb * 1024, availableBytes: availableKb * 1024 }
}

async function memoryUsedPercent(): Promise<number> {
  try {
    const parsed = parseMeminfo(await readFile('/proc/meminfo', 'utf8'))
    if (parsed) return Math.round((1 - parsed.availableBytes / parsed.totalBytes) * 1000) / 10
  } catch {
    // Not Linux, or /proc is unavailable.
  }
  const total = totalmem()
  return Math.round((1 - freemem() / total) * 1000) / 10
}

async function freeBytes(path: string | undefined): Promise<number | null> {
  if (!path) return null
  try {
    const stats = await statfs(path)
    return stats.bavail * stats.bsize
  } catch {
    return null
  }
}

export async function getDeviceStatus(): Promise<DeviceStatus> {
  if (demoEnabled()) {
    return {
      hostname: 'nodi-demo', architecture: 'arm64', uptimeSeconds: 86400,
      loadAverage: [0.24, 0.18, 0.21], memoryUsedPercent: 43.2,
      temperatureC: process.env.NODI_DEMO_SCENARIO === 'thermal' ? 79 : 51.8,
      dataFreeBytes: 9 * 1024 ** 3, bitcoinDataFreeBytes: 132 * 1024 ** 3,
    }
  }
  const dataPath = process.env.NODI_DATA_PATH ?? '/data'
  const bitcoinPath = process.env.NODI_BITCOIN_DATA_PATH
  const [dataFreeBytes, bitcoinDataFreeBytes, temperatureC, memory] = await Promise.all([
    freeBytes(dataPath),
    freeBytes(bitcoinPath),
    readTemperature(),
    memoryUsedPercent(),
  ])
  return {
    hostname: hostname(),
    architecture: arch(),
    uptimeSeconds: Math.round(uptime()),
    loadAverage: loadavg().map((value) => Math.round(value * 100) / 100),
    memoryUsedPercent: memory,
    temperatureC,
    dataFreeBytes,
    bitcoinDataFreeBytes,
  }
}
