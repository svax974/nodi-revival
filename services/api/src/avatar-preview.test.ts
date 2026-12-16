import { test } from 'node:test'
import { strict as assert } from 'node:assert'
import type { IndexEntry } from './avatar-catalog.js'
import { isDisplayablePng } from './avatar-pack-dir.js'
import { Lru, matchesSignedPreview, PREVIEW_LIMITS, PreviewStore } from './avatar-preview.js'
import { entryWithPreview, pngBytes } from './avatar-test-support.js'

const archive = Buffer.from('zip')
const png = pngBytes(8, 8, 10)
const entry = (id: string, data = png): IndexEntry => entryWithPreview(id, '1.0.0', archive, data)

function deferred<T>(): { promise: Promise<T>; resolve: (value: T) => void; reject: (reason: unknown) => void } {
  let resolve!: (value: T) => void, reject!: (reason: unknown) => void
  const promise = new Promise<T>((a, b) => { resolve = a; reject = b })
  return { promise, resolve, reject }
}
const tick = () => new Promise((done) => setImmediate(done))

test('isDisplayablePng reads the IHDR from the bytes and bounds size and dimensions', () => {
  assert.equal(isDisplayablePng(pngBytes(1, 1)), true)
  assert.equal(isDisplayablePng(pngBytes(2048, 2048)), true)
  assert.equal(isDisplayablePng(pngBytes(2049, 8)), false)
  assert.equal(isDisplayablePng(pngBytes(8, 2049)), false)
  assert.equal(isDisplayablePng(pngBytes(0, 8)), false)
  assert.equal(isDisplayablePng(pngBytes(8, 8, 256 << 10)), false, 'over 256 KB')
  assert.equal(isDisplayablePng(Buffer.from('<svg onload=alert(1)>')), false)
  const badChunk = pngBytes(8, 8); badChunk.write('IDAT', 12)
  assert.equal(isDisplayablePng(badChunk), false, 'the first chunk must be IHDR')
  const badLength = pngBytes(8, 8); badLength.writeUInt32BE(14, 8)
  assert.equal(isDisplayablePng(badLength), false)
  assert.equal(isDisplayablePng(pngBytes(8, 8).subarray(0, 20)), false, 'truncated header')
})

test('matchesSignedPreview needs size, sha256 and a valid PNG', () => {
  const good = entry('night_drive')
  assert.equal(matchesSignedPreview(png, good), true)
  assert.equal(matchesSignedPreview(pngBytes(9, 9, 10), good), false, 'same size, other bytes')
  assert.equal(matchesSignedPreview(Buffer.concat([png, Buffer.from([0])]), good), false, 'other size')
  const { previewSha256: _hash, ...unsigned } = good
  assert.equal(matchesSignedPreview(png, unsigned), false, 'an entry without a signed hash verifies nothing')
})

test('the LRU drops the least recently used entry, not everything', () => {
  const lru = new Lru<number>(3)
  lru.set('a', 1); lru.set('b', 2); lru.set('c', 3)
  lru.get('a') // a is now the freshest
  lru.set('d', 4)
  assert.equal(lru.size, 3)
  assert.deepEqual(['a', 'b', 'c', 'd'].map((key) => lru.get(key)), [1, undefined, 3, 4])
})

test('N concurrent requests for one id make one upstream fetch', async () => {
  let fetches = 0
  const gate = deferred<Buffer>()
  const store = new PreviewStore(() => { fetches += 1; return gate.promise })
  const answers = Array.from({ length: 30 }, () => store.get(entry('night_drive')))
  await tick()
  gate.resolve(png)
  assert.ok((await Promise.all(answers)).every((bytes) => bytes?.equals(png)))
  assert.equal(fetches, 1)
  await store.get(entry('night_drive'))
  assert.equal(fetches, 1, 'then served from the cache')
})

test('a failure is not retried within the TTL, and is afterwards', async () => {
  let fetches = 0, clock = 1_000
  const store = new PreviewStore(() => { fetches += 1; return Promise.reject(new Error('down')) }, () => clock)
  assert.equal(await store.get(entry('night_drive')), null)
  assert.equal(await store.get(entry('night_drive')), null)
  clock += PREVIEW_LIMITS.failureTtlMs - 1
  assert.equal(await store.get(entry('night_drive')), null)
  assert.equal(fetches, 1, 'inside the TTL')
  clock += 1
  assert.equal(await store.get(entry('night_drive')), null)
  assert.equal(fetches, 2, 'after the TTL')
})

test('bytes that fail the signed hash are refused and remembered as a failure', async () => {
  let fetches = 0
  const store = new PreviewStore(() => { fetches += 1; return Promise.resolve(pngBytes(9, 9, 10)) })
  assert.equal(await store.get(entry('night_drive')), null)
  assert.equal(await store.get(entry('night_drive')), null)
  assert.equal(fetches, 1)
  assert.equal(store.peek(entry('night_drive')), null, 'unverified bytes never reach the cache')
})

test('at most two downloads run at once', async () => {
  let running = 0, peak = 0
  const gates = new Map<string, ReturnType<typeof deferred<Buffer>>>()
  const store = new PreviewStore((item) => {
    running += 1; peak = Math.max(peak, running)
    const gate = deferred<Buffer>(); gates.set(item.id, gate)
    return gate.promise.finally(() => { running -= 1 })
  })
  const ids = ['pack_a', 'pack_b', 'pack_c', 'pack_d', 'pack_e']
  const answers = ids.map((id) => store.get(entry(id)))
  await tick()
  assert.equal(gates.size, PREVIEW_LIMITS.concurrentDownloads, 'the others wait')
  for (const id of ids) {
    while (!gates.has(id)) await tick()
    gates.get(id)!.resolve(png)
    await tick()
  }
  assert.ok((await Promise.all(answers)).every((bytes) => bytes !== null))
  assert.equal(peak, PREVIEW_LIMITS.concurrentDownloads)
})

test('the preview cache is an LRU of bounded size', async () => {
  let fetches = 0
  const store = new PreviewStore(() => { fetches += 1; return Promise.resolve(png) })
  for (let i = 0; i < PREVIEW_LIMITS.cacheEntries; i += 1) await store.get(entry(`pack_${i}`))
  await store.get(entry('pack_0')) // refresh the oldest
  await store.get(entry('pack_new')) // evicts pack_1, not pack_0
  assert.notEqual(store.peek(entry('pack_0')), null)
  assert.equal(store.peek(entry('pack_1')), null)
  assert.notEqual(store.peek(entry('pack_2')), null, 'the cache is not cleared wholesale')
  assert.equal(fetches, PREVIEW_LIMITS.cacheEntries + 1)
})
