import { request } from 'node:http'

type LoraPath = 'status' | 'snapshot' | 'messages'

const socketPath = process.env.NODI_LORA_SOCKET
const port = process.env.NODI_LORA_PORT
const token = process.env.NODI_LORA_TOKEN

export const loraEnabled = !!token && (!!socketPath || !!port)

export type LoraSummary = {
  phase: 'disconnected' | 'syncing' | 'ready' | 'unavailable'
  simulated: boolean
  nodeCount: number
  messageCount: number
}

export function loraRequest(path: LoraPath, body?: unknown): Promise<{ status: number; body: unknown }> {
  return new Promise((resolve, reject) => {
    const data = body === undefined ? undefined : JSON.stringify(body)
    const upstream = request({
      ...(socketPath ? { socketPath } : { hostname: '127.0.0.1', port: Number(port) }),
      path: `/v1/${path}`,
      method: data === undefined ? 'GET' : 'POST',
      headers: {
        authorization: `Bearer ${token}`,
        accept: 'application/json',
        ...(data === undefined ? {} : {
          'content-type': 'application/json',
          'content-length': Buffer.byteLength(data),
        }),
      },
      signal: AbortSignal.timeout(path === 'status' ? 1000 : 5000),
    }, (response) => {
      const chunks: Buffer[] = []
      let size = 0
      response.on('data', (chunk: Buffer) => {
        size += chunk.length
        if (size > 2_000_000) {
          response.destroy(new Error('LoRa response too large'))
          return
        }
        chunks.push(chunk)
      })
      response.on('error', reject)
      response.on('end', () => {
        try {
          resolve({ status: response.statusCode ?? 502, body: JSON.parse(Buffer.concat(chunks).toString('utf8')) })
        } catch {
          reject(new Error('Invalid LoRa response'))
        }
      })
    })
    upstream.on('error', reject)
    upstream.end(data)
  })
}

export async function loraSummary(): Promise<LoraSummary | undefined> {
  if (!loraEnabled) return undefined
  try {
    const { status, body } = await loraRequest('status')
    if (status === 200) {
      const { phase, simulated, nodeCount, messageCount } = body as LoraSummary
      return { phase, simulated, nodeCount, messageCount }
    }
  } catch {
    // The local service can be unavailable independently of the cockpit.
  }
  return { phase: 'unavailable', simulated: false, nodeCount: 0, messageCount: 0 }
}
