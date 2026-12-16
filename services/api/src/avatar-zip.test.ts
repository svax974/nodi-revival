import { test } from 'node:test'
import { strict as assert } from 'node:assert'
import { readFileSync } from 'node:fs'
import { deflateRawSync } from 'node:zlib'
import { resolve } from 'node:path'
import { AvatarError } from './avatar-errors.js'
import { ARCHIVE_LIMITS, readArchive } from './avatar-zip.js'
import { buildZip, fixtureDirectory, vectorPackSpecs, type ZipSpec } from './avatar-test-support.js'

function refused(zip: Buffer, pattern: RegExp): void {
  assert.throws(() => readArchive(zip), (error: unknown) => error instanceof AvatarError && error.code === 'archive' && pattern.test(error.message))
}
const ok: ZipSpec = { name: 'avatar.json', data: '{}' }

test('reads the real catalogue archive and a generated vector pack, stored and deflated', () => {
  const real = readArchive(readFileSync(resolve(fixtureDirectory, 'aether-1.0.0.zip')))
  assert.deepEqual(real.map((file) => file.name), ['avatar.json'])
  assert.equal(JSON.parse(real[0]!.data.toString('utf8')).id, 'aether')
  const generated = readArchive(buildZip(vectorPackSpecs('night_drive', '1.0.0')))
  assert.ok(generated.some((file) => file.name === 'parts/eyes.json'))
  const stored = readArchive(buildZip([{ name: 'avatar.json', data: 'abc', method: 0 }]))
  assert.equal(stored[0]!.data.toString(), 'abc')
})

test('refuses unsafe entry names', () => {
  for (const name of ['../x', 'a/../../x', '/etc/passwd', 'a//b', './x', 'a/./b', 'dir/', '.hidden', 'a\\b', 'x'.repeat(200), 'café.json', 'a b.json']) {
    refused(buildZip([ok, { name, data: 'x' }]), /entry name|path component|directory entry/)
  }
})

test('refuses duplicates, also across case, and a file standing where a directory is needed', () => {
  refused(buildZip([ok, { name: 'a.json', data: '1' }, { name: 'a.json', data: '2' }]), /duplicate/)
  refused(buildZip([ok, { name: 'a.json', data: '1' }, { name: 'A.json', data: '2' }]), /duplicate/)
  refused(buildZip([ok, { name: 'parts', data: '1' }, { name: 'parts/eyes.json', data: '2' }]), /under the file/)
})

test('refuses directory entries, symlinks and special files', () => {
  refused(buildZip([ok, { name: 'parts/', data: '' }]), /directory entry/)
  refused(buildZip([ok, { name: 'link', data: 'avatar.json', unixMode: 0o120777 }]), /not a regular file/)
  refused(buildZip([ok, { name: 'dir', data: '', unixMode: 0o040755 }]), /not a regular file/)
})

test('refuses too many entries', () => {
  const many = Array.from({ length: ARCHIVE_LIMITS.maxEntries + 1 }, (_, index) => ({ name: `f${index}.json`, data: '1' }))
  refused(buildZip(many), /more than 64/)
  assert.equal(readArchive(buildZip(many.slice(0, ARCHIVE_LIMITS.maxEntries))).length, 64)
})

test('refuses an expansion bomb, whether the header tells the truth or lies', () => {
  const huge = Buffer.alloc(ARCHIVE_LIMITS.maxUnpackedBytes + 1, 0)
  assert.ok(deflateRawSync(huge).length < 50_000, 'the bomb must be small when compressed')
  refused(buildZip([ok, { name: 'big.bin', data: huge }]), /declared size exceeds/)
  refused(buildZip([ok, { name: 'big.bin', data: huge, declaredSize: 100 }]), /does not inflate to its declared size/)
  refused(buildZip([ok, { name: 'a.bin', data: Buffer.alloc(3 << 20) }, { name: 'b.bin', data: Buffer.alloc(2 << 20) }]), /declared size exceeds/)
  refused(buildZip([ok, { name: 'small.bin', data: 'hello', declaredSize: 50 }]), /does not inflate|is 5 bytes/)
})

test('refuses unsupported compression, encryption, bad checksums and name tricks', () => {
  const bzip = buildZip([ok])
  bzip.writeUInt16LE(12, bzip.indexOf(Buffer.from([0x50, 0x4b, 0x01, 0x02])) + 10)
  refused(bzip, /unsupported compression method 12/)
  refused(buildZip([ok, { name: 'secret.bin', data: 'x', flags: 1 }]), /encrypted/)
  refused(buildZip([{ name: 'avatar.json', data: '{}', crc: 1234 }]), /checksum mismatch/)
  refused(buildZip([{ name: 'avatar.json', data: '{}', localName: '../evil' }]), /local name differs/)
})

test('refuses malformed containers', () => {
  refused(Buffer.from('not a zip at all, but long enough to be looked at'), /end of central directory/)
  refused(Buffer.alloc(10), /archive size/)
  refused(buildZip([ok], { trailing: Buffer.from('junk') }), /end of central directory/)
  refused(buildZip([]), /empty archive/)
  refused(buildZip([ok], { entryCountOverride: 3 }), /multi-disk|corrupt|size mismatch/)
  refused(Buffer.alloc(ARCHIVE_LIMITS.maxArchiveBytes + 1), /archive size/)
})
