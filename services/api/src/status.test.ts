import assert from 'node:assert/strict'
import { mkdtemp, rm, writeFile } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import test from 'node:test'
import {
  bitcoinRpcTimeoutMs,
  getBitcoinStatus,
  getDeviceStatus,
  getMinerStatus,
  parseMeminfo,
  parseMinerLog,
  readTail,
  staleBitcoinSnapshot,
} from './status.js'

test('simulates all status sources without calling Bitcoin RPC', async (t) => {
  const previousDemo = process.env.NODI_DEMO
  const previousScenario = process.env.NODI_DEMO_SCENARIO
  t.after(() => {
    if (previousDemo === undefined) delete process.env.NODI_DEMO
    else process.env.NODI_DEMO = previousDemo
    if (previousScenario === undefined) delete process.env.NODI_DEMO_SCENARIO
    else process.env.NODI_DEMO_SCENARIO = previousScenario
  })
  const rpc = t.mock.method(globalThis, 'fetch', () => { throw new Error('RPC called in demo mode') })
  process.env.NODI_DEMO = 'true'
  process.env.NODI_DEMO_SCENARIO = 'sync'
  assert.equal((await getBitcoinStatus()).status, 'syncing')
  assert.equal((await getMinerStatus()).status, 'disabled')
  assert.equal((await getMinerStatus(true)).status, 'paused-sync')
  process.env.NODI_DEMO_SCENARIO = 'ready'
  assert.equal((await getBitcoinStatus()).progress, 100)
  assert.equal((await getMinerStatus(true)).status, 'running')
  process.env.NODI_DEMO_SCENARIO = 'thermal'
  assert.equal((await getMinerStatus(true)).status, 'thermal-stop')
  assert.equal((await getDeviceStatus()).temperatureC, 79)
  assert.equal(rpc.mock.callCount(), 0)
})

test('uses a safe Bitcoin RPC timeout', () => {
  assert.equal(bitcoinRpcTimeoutMs(undefined), 15000)
  assert.equal(bitcoinRpcTimeoutMs('12000'), 12000)
  assert.equal(bitcoinRpcTimeoutMs('invalid'), 15000)
  assert.equal(bitcoinRpcTimeoutMs('500'), 15000)
})

test('reports an unconfigured opt-in miner as disabled', async () => {
  const previousEnabled = process.env.MINER_ENABLED
  const previousStatePath = process.env.MINER_STATE_PATH
  const previousLogPath = process.env.MINER_LOG_PATH

  process.env.MINER_ENABLED = 'false'
  process.env.MINER_STATE_PATH = '/tmp/nodi-test-missing-miner-state.json'
  process.env.MINER_LOG_PATH = '/tmp/nodi-test-missing-miner-log.txt'

  try {
    const status = await getMinerStatus()
    assert.equal(status.status, 'disabled')
    assert.equal(status.enabled, false)
    assert.equal(status.message, 'Mineur désactivé par défaut')
  } finally {
    if (previousEnabled === undefined) delete process.env.MINER_ENABLED
    else process.env.MINER_ENABLED = previousEnabled
    if (previousStatePath === undefined) delete process.env.MINER_STATE_PATH
    else process.env.MINER_STATE_PATH = previousStatePath
    if (previousLogPath === undefined) delete process.env.MINER_LOG_PATH
    else process.env.MINER_LOG_PATH = previousLogPath
  }
})

test('reads only the tail of a large miner log', async () => {
  const directory = await mkdtemp(join(tmpdir(), 'nodi-tail-test-'))
  const path = join(directory, 'miner.log')
  try {
    await writeFile(path, `${'x'.repeat(200_000)}thread 0: 12.5 khash/s\n`)
    const tail = await readTail(path, 1024)
    assert.ok(tail.length <= 1024)
    assert.match(tail, /thread 0: 12\.5 khash\/s/)
  } finally {
    await rm(directory, { recursive: true, force: true })
  }
})

test('parses the last accepted share and hashrate from the tail', () => {
  assert.deepEqual(
    parseMinerLog('thread 0: 10.0 khash/s\nthread 1: 2.5 khash/s\naccepted 3/4\n'),
    { acceptedShares: 3, hashRateKh: 12.5 },
  )
})

test('uses the latest cpuminer rate per thread and skips the rate reported with a share', () => {
  const log = [
    '[2026-12-16 04:50:06] thread 0: 21073804 hashes, 367.21 khash/s',
    '[2026-12-16 04:50:10] thread 1: 20100000 hashes, 335.00 khash/s',
    '[2026-12-16 04:51:07] thread 0: 22032867 hashes, 357.52 khash/s',
    '[2026-12-16 04:51:30] accepted: 4/4 (100.00%), 714.41 khash/s (yay!!!)',
    '[2026-12-16 04:51:57] thread 0: 21451420 hashes, 435.26 khash/s',
  ].join('\n')
  assert.deepEqual(parseMinerLog(log), { acceptedShares: 4, hashRateKh: 770.26 })
})

test('uses MemAvailable rather than MemFree for memory pressure', () => {
  assert.deepEqual(
    parseMeminfo('MemTotal: 1000 kB\nMemFree: 10 kB\nMemAvailable: 250 kB\n'),
    { totalBytes: 1000 * 1024, availableBytes: 250 * 1024 },
  )
  assert.equal(parseMeminfo('not a meminfo file'), null)
})

test('serves the last good Bitcoin snapshot only inside the stale window', () => {
  const value = {
    status: 'syncing' as const, chain: 'main', blocks: 1, headers: 2, progress: 50,
    peers: 3, version: 310000, pruned: false, sizeOnDisk: 10,
  }
  const lastGood = { value, at: 1_000_000 }
  assert.deepEqual(
    staleBitcoinSnapshot(lastGood, 1_000_000 + 60_000, 300_000, 'RPC slow'),
    { ...value, stale: true, error: 'RPC slow' },
  )
  assert.equal(staleBitcoinSnapshot(lastGood, 1_000_000 + 300_001, 300_000, 'RPC slow'), null)
  assert.equal(staleBitcoinSnapshot(null, 1_000_000, 300_000, 'RPC down'), null)
})

test('reads an empty tail without failing', async () => {
  const directory = await mkdtemp(join(tmpdir(), 'nodi-tail-empty-'))
  const path = join(directory, 'miner.log')
  try {
    await writeFile(path, '')
    assert.equal(await readTail(path, 1024), '')
  } finally {
    await rm(directory, { recursive: true, force: true })
  }
})
