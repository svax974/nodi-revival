import { test } from 'node:test'
import { strict as assert } from 'node:assert'
import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { AvatarError, type AvatarErrorCode } from './avatar-errors.js'
import { CatalogClient, loadTrustedKeys, verifyIndex } from './avatar-catalog.js'
import { FETCH_LIMITS, checkUrl, fetchLimited } from './avatar-http.js'
import { engineRoot, entryFor, fixtureDirectory, newCatalogueKey, signedIndex, startCatalogue } from './avatar-test-support.js'

const realKeys = loadTrustedKeys(resolve(engineRoot, 'standard/trusted-keys.json'))
const realIndex = readFileSync(resolve(fixtureDirectory, 'index.json'))
const realSignature = readFileSync(resolve(fixtureDirectory, 'index.json.sig'), 'utf8')

function code(action: () => unknown): AvatarErrorCode | 'no error' {
  try { action() } catch (error) { return error instanceof AvatarError ? error.code : 'no error' }
  return 'no error'
}
async function codeOf(action: () => Promise<unknown>): Promise<AvatarErrorCode | 'no error'> {
  try { await action() } catch (error) { return error instanceof AvatarError ? error.code : 'no error' }
  return 'no error'
}

test('the index signed by the Python publisher verifies in Node with the shipped public key', () => {
  const index = verifyIndex(realIndex, realSignature, realKeys)
  assert.equal(index.schemaVersion, 1)
  assert.equal(index.keyId, 'key-1')
  assert.ok(index.sequence >= 1 && index.packs.length >= 1)
  assert.ok(index.packs.every((pack) => pack.kind === 'procedural' || pack.kind === 'vector'))
})

test('refuses a tampered index, a wrong key, an unknown keyId and a malformed signature', () => {
  const flipped = Buffer.from(realIndex)
  const at = flipped.indexOf(Buffer.from('aether'))
  flipped.writeUInt8(flipped.readUInt8(at) ^ 1, at)
  assert.equal(code(() => verifyIndex(flipped, realSignature, realKeys)), 'signature')
  assert.equal(code(() => verifyIndex(Buffer.concat([realIndex, Buffer.from(' ')]), realSignature, realKeys)), 'signature', 'signed over the EXACT bytes')
  const other = newCatalogueKey('key-1')
  assert.equal(code(() => verifyIndex(realIndex, realSignature, [other.trusted])), 'signature')
  assert.equal(code(() => verifyIndex(realIndex, realSignature, [{ ...realKeys[0]!, keyId: 'key-9' }])), 'unknown-key')
  assert.equal(code(() => verifyIndex(realIndex, realSignature, [])), 'unknown-key')
  for (const bad of ['', 'AAAA', realSignature.slice(0, 40), `${realSignature.trim().slice(0, 86)}AA`]) assert.equal(code(() => verifyIndex(realIndex, bad, realKeys)), 'signature', bad)
  assert.equal(code(() => verifyIndex(Buffer.from('nope'), realSignature, realKeys)), 'malformed')
  assert.equal(code(() => verifyIndex(Buffer.from('[]'), realSignature, realKeys)), 'malformed')
})

test('a well-signed index is still refused when its schemaVersion or content is wrong', () => {
  const key = newCatalogueKey()
  const archive = Buffer.from('zip')
  const good = entryFor('night_drive', '1.0.0', archive)
  const accept = (index: { bytes: Buffer; signature: string }) => verifyIndex(index.bytes, index.signature, [key.trusted])
  assert.equal(accept(signedIndex(key, [good])).packs[0]!.id, 'night_drive')
  assert.equal(code(() => accept(signedIndex(key, [good], { schemaVersion: 2 }))), 'schema')
  assert.equal(code(() => accept(signedIndex(key, [good], { sequence: -1 }))), 'malformed')
  assert.equal(code(() => accept(signedIndex(key, [good, good]))), 'malformed')
  for (const bad of [{ id: 'Bad-Id' }, { version: '1.0' }, { file: '../x.zip' }, { file: 'a/b.zip' }, { size: 3 << 20 }, { size: 0 }, { sha256: 'xyz' }, { kind: 'Vector' }, { previewFile: '/etc/passwd' },
    // The three preview fields come together or not at all, and are bounded.
    { previewFile: 'a.png' }, { previewSize: 10 }, { previewSha256: 'a'.repeat(64) }, { previewFile: 'a.png', previewSize: 10 },
    { previewFile: 'a.png', previewSha256: 'a'.repeat(64) }, { previewSize: 10, previewSha256: 'a'.repeat(64) },
    { previewFile: 'a.png', previewSize: 0, previewSha256: 'a'.repeat(64) }, { previewFile: 'a.png', previewSize: (256 << 10) + 1, previewSha256: 'a'.repeat(64) },
    { previewFile: 'a.png', previewSize: 1.5, previewSha256: 'a'.repeat(64) }, { previewFile: 'a.png', previewSize: 10, previewSha256: 'XYZ' }]) {
    assert.equal(code(() => accept(signedIndex(key, [{ ...good, ...bad }]))), 'malformed', JSON.stringify(bad))
  }
})

test('an index entry carries its three preview fields together', () => {
  const key = newCatalogueKey()
  const good = { ...entryFor('night_drive', '1.0.0', Buffer.from('zip')), previewFile: 'night.png', previewSize: 1203, previewSha256: 'b'.repeat(64) }
  const signed = signedIndex(key, [good])
  const [entry] = verifyIndex(signed.bytes, signed.signature, [key.trusted]).packs
  assert.deepEqual([entry!.previewFile, entry!.previewSize, entry!.previewSha256], ['night.png', 1203, 'b'.repeat(64)])
})

test('loads the trusted keys file and refuses a malformed one', () => {
  assert.equal(realKeys[0]!.keyId, 'key-1')
  assert.throws(() => loadTrustedKeys(resolve(fixtureDirectory, 'index.json')), /trusted-keys/)
})

test('URLs: HTTPS only, plain http on loopback solely when explicitly allowed', () => {
  checkUrl(new URL('https://github.com/x'), false)
  assert.equal(code(() => checkUrl(new URL('http://github.com/x'), false)), 'insecure-url')
  assert.equal(code(() => checkUrl(new URL('http://127.0.0.1/x'), false)), 'insecure-url')
  assert.equal(code(() => checkUrl(new URL('http://example.com/x'), true)), 'insecure-url')
  assert.equal(code(() => checkUrl(new URL('ftp://127.0.0.1/x'), true)), 'insecure-url')
  assert.equal(code(() => checkUrl(new URL('http://127.0.0.1:1/x'), true)), 'no error')
})

test('downloads over the loopback with limits enforced while streaming', async () => {
  const catalogue = await startCatalogue({ 'ok.bin': Buffer.alloc(100, 1), 'big.bin': Buffer.alloc(5000, 2) })
  try {
    const options = { allowInsecure: true, maxBytes: 1000, timeoutMs: 2000 }
    assert.equal((await fetchLimited(new URL('ok.bin', catalogue.url), options)).length, 100)
    assert.equal(await codeOf(() => fetchLimited(new URL('big.bin', catalogue.url), options)), 'too-large')
    assert.equal(await codeOf(() => fetchLimited(new URL('absent.bin', catalogue.url), options)), 'http')
    assert.equal(await codeOf(() => fetchLimited(new URL('ok.bin', catalogue.url), { ...options, allowInsecure: false })), 'insecure-url')
    // A server that lies about nothing and just streams: the cap still stops it.
    catalogue.files.set('huge.bin', Buffer.alloc(FETCH_LIMITS.archiveBytes + 10))
    assert.equal(await codeOf(() => fetchLimited(new URL('huge.bin', catalogue.url), { ...options, maxBytes: FETCH_LIMITS.archiveBytes })), 'too-large')
  } finally { await catalogue.close() }
})

test('redirects: followed within the limit, refused to plain http off-loopback and beyond five hops', async () => {
  const catalogue = await startCatalogue({ 'final.bin': Buffer.alloc(10, 3) })
  try {
    const options = { allowInsecure: true, maxBytes: 100, timeoutMs: 2000 }
    catalogue.redirects.set('a', `${catalogue.url}final.bin`)
    assert.equal((await fetchLimited(new URL('a', catalogue.url), options)).length, 10)
    catalogue.redirects.set('to-http', 'http://example.com/final.bin')
    assert.equal(await codeOf(() => fetchLimited(new URL('to-http', catalogue.url), options)), 'redirect')
    for (let hop = 0; hop < 8; hop += 1) catalogue.redirects.set(`hop${hop}`, `${catalogue.url}hop${hop + 1}`)
    assert.equal(await codeOf(() => fetchLimited(new URL('hop0', catalogue.url), options)), 'redirect')
    for (let hop = 0; hop < 4; hop += 1) catalogue.redirects.set(`ok${hop}`, `${catalogue.url}ok${hop + 1}`)
    catalogue.redirects.set('ok4', `${catalogue.url}final.bin`)
    assert.equal((await fetchLimited(new URL('ok0', catalogue.url), options)).length, 10)
  } finally { await catalogue.close() }
})

test('offline and timeout are typed; the client fetches the index and the signature', async () => {
  assert.equal(await codeOf(() => new CatalogClient({ baseUrl: 'http://127.0.0.1:9/c/', allowInsecure: true, timeoutMs: 1000 }).fetchIndex()), 'offline')
  const slow = await startCatalogue()
  try {
    slow.files.set('index.json', Buffer.alloc(1))
    const hang = new CatalogClient({ baseUrl: slow.url, allowInsecure: true, timeoutMs: 500, fetchImpl: () => new Promise((_, reject) => setTimeout(() => reject(Object.assign(new Error('t'), { name: 'TimeoutError' })), 20)) })
    assert.equal(await codeOf(() => hang.fetchIndex()), 'timeout')
    slow.files.set('index.json', realIndex)
    slow.files.set('index.json.sig', Buffer.from(realSignature))
    const fetched = await new CatalogClient({ baseUrl: slow.url, allowInsecure: true }).fetchIndex()
    assert.equal(verifyIndex(fetched.bytes, fetched.signature, realKeys).keyId, 'key-1')
    assert.equal(await codeOf(() => new CatalogClient({ baseUrl: slow.url }).fetchIndex()), 'insecure-url')
    assert.equal(await codeOf(() => new CatalogClient({ baseUrl: 'not a url' }).fetchIndex()), 'insecure-url')
  } finally { await slow.close() }
})
