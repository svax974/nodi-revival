import { crc32, inflateRawSync } from 'node:zlib'
import { AvatarError } from './avatar-errors.js'

/**
 * Minimal reader for the archives of the avatar catalogue (docs/AVATAR_CATALOG.md
 * section 5). It reads the central directory, supports stored and deflate
 * entries only, and refuses everything the install rules forbid. It never
 * touches the filesystem: callers receive names and bytes and write them
 * themselves, after the zip-slip check of `safeTarget`.
 */
export const ARCHIVE_LIMITS = { maxArchiveBytes: 2 << 20, maxEntries: 64, maxUnpackedBytes: 4 << 20, maxNameLength: 128 } as const

export interface ZipFile { name: string; data: Buffer }

const EOCD = 0x06054b50, CENTRAL = 0x02014b50, LOCAL = 0x04034b50
const namePattern = /^[A-Za-z0-9_][A-Za-z0-9_./-]*$/

function refuse(reason: string): never { throw new AvatarError('archive', reason) }

function checkName(name: string): void {
  if (name.length > ARCHIVE_LIMITS.maxNameLength || !namePattern.test(name)) refuse(`invalid entry name ${JSON.stringify(name.slice(0, 40))}`)
  if (name.endsWith('/')) refuse(`directory entry ${name}`)
  for (const part of name.split('/')) if (part === '' || part === '.' || part === '..') refuse(`invalid path component in ${name}`)
}

function findEndOfDirectory(zip: Buffer): number {
  const lowest = Math.max(0, zip.length - 22 - 0xffff)
  for (let offset = zip.length - 22; offset >= lowest; offset -= 1) {
    if (zip.readUInt32LE(offset) === EOCD && offset + 22 + zip.readUInt16LE(offset + 20) === zip.length) return offset
  }
  return refuse('no end of central directory (or trailing data)')
}

interface Entry { name: string; method: number; crc: number; compressed: number; size: number; offset: number }

function readDirectory(zip: Buffer): Entry[] {
  const end = findEndOfDirectory(zip)
  const diskEntries = zip.readUInt16LE(end + 8), entries = zip.readUInt16LE(end + 10)
  const directorySize = zip.readUInt32LE(end + 12), directoryOffset = zip.readUInt32LE(end + 16)
  if (zip.readUInt16LE(end + 4) !== 0 || zip.readUInt16LE(end + 6) !== 0 || diskEntries !== entries) refuse('multi-disk archive')
  if (entries === 0xffff || directoryOffset === 0xffffffff || directorySize === 0xffffffff) refuse('zip64 archive')
  if (entries === 0) refuse('empty archive')
  if (entries > ARCHIVE_LIMITS.maxEntries) refuse(`more than ${ARCHIVE_LIMITS.maxEntries} entries`)
  if (directoryOffset + directorySize !== end) refuse('central directory is not where the end record says')
  const result: Entry[] = []
  let cursor = directoryOffset
  for (let index = 0; index < entries; index += 1) {
    if (cursor + 46 > end || zip.readUInt32LE(cursor) !== CENTRAL) refuse('corrupt central directory')
    const madeBy = zip.readUInt16LE(cursor + 4), flags = zip.readUInt16LE(cursor + 8)
    const nameLength = zip.readUInt16LE(cursor + 28), extraLength = zip.readUInt16LE(cursor + 30), commentLength = zip.readUInt16LE(cursor + 32)
    const attributes = zip.readUInt32LE(cursor + 38)
    if (cursor + 46 + nameLength + extraLength + commentLength > end) refuse('corrupt central directory')
    const name = zip.subarray(cursor + 46, cursor + 46 + nameLength).toString('latin1')
    checkName(name)
    if ((flags & 1) !== 0) refuse(`encrypted entry ${name}`)
    const method = zip.readUInt16LE(cursor + 10)
    if (method !== 0 && method !== 8) refuse(`unsupported compression method ${method} in ${name}`)
    // Unix hosts store the file type in the top 16 bits of the external attributes.
    const type = madeBy >> 8 === 3 ? (attributes >>> 16) & 0o170000 : 0
    if (type !== 0 && type !== 0o100000) refuse(`${name} is not a regular file`)
    result.push({
      name, method, crc: zip.readUInt32LE(cursor + 16), compressed: zip.readUInt32LE(cursor + 20),
      size: zip.readUInt32LE(cursor + 24), offset: zip.readUInt32LE(cursor + 42),
    })
    cursor += 46 + nameLength + extraLength + commentLength
  }
  if (cursor !== end) refuse('central directory size mismatch')
  return result
}

function checkDeclared(entries: Entry[]): void {
  const seen = new Set<string>()
  let total = 0
  // Parents first, so a file and a directory of the same name are caught whatever the order.
  for (const entry of [...entries].sort((a, b) => a.name.length - b.name.length)) {
    const folded = entry.name.toLowerCase()
    if (seen.has(folded)) refuse(`duplicate entry ${entry.name}`)
    seen.add(folded)
    total += entry.size
    for (let slash = entry.name.indexOf('/'); slash !== -1; slash = entry.name.indexOf('/', slash + 1)) {
      if (seen.has(entry.name.slice(0, slash).toLowerCase())) refuse(`${entry.name} sits under the file ${entry.name.slice(0, slash)}`)
    }
    if (entry.size > ARCHIVE_LIMITS.maxUnpackedBytes || total > ARCHIVE_LIMITS.maxUnpackedBytes) refuse(`declared size exceeds ${ARCHIVE_LIMITS.maxUnpackedBytes} bytes`)
  }
}

function entryData(zip: Buffer, entry: Entry, directoryOffset: number): Buffer {
  const { offset } = entry
  if (offset + 30 > directoryOffset || zip.readUInt32LE(offset) !== LOCAL) refuse(`bad local header for ${entry.name}`)
  const nameLength = zip.readUInt16LE(offset + 26), extraLength = zip.readUInt16LE(offset + 28)
  const start = offset + 30 + nameLength + extraLength, stop = start + entry.compressed
  if (stop > directoryOffset) refuse(`data of ${entry.name} overruns the archive`)
  if (zip.subarray(offset + 30, offset + 30 + nameLength).toString('latin1') !== entry.name) refuse(`local name differs for ${entry.name}`)
  const raw = zip.subarray(start, stop)
  if (entry.method === 0) {
    if (entry.compressed !== entry.size) refuse(`stored entry ${entry.name} has two sizes`)
    return raw
  }
  try {
    // The cap is the DECLARED size: a header that lies about a bomb stops at its own claim.
    return inflateRawSync(raw, { maxOutputLength: Math.max(entry.size, 1) })
  } catch {
    return refuse(`${entry.name} does not inflate to its declared size`)
  }
}

function checkNoOverlap(entries: Entry[], zip: Buffer): void {
  const ranges = entries.map((entry) => {
    const start = entry.offset, length = 30 + zip.readUInt16LE(start + 26) + zip.readUInt16LE(start + 28) + entry.compressed
    return [start, start + length] as const
  }).sort((a, b) => a[0] - b[0])
  for (let index = 1; index < ranges.length; index += 1) if (ranges[index]![0] < ranges[index - 1]![1]) refuse('overlapping entries')
}

/** Reads every file of a catalogue archive, or throws an `AvatarError('archive')`. */
export function readArchive(zip: Buffer): ZipFile[] {
  if (zip.length < 22 || zip.length > ARCHIVE_LIMITS.maxArchiveBytes) refuse(`archive size ${zip.length} outside 22..${ARCHIVE_LIMITS.maxArchiveBytes}`)
  const entries = readDirectory(zip)
  checkDeclared(entries)
  const directoryOffset = zip.readUInt32LE(findEndOfDirectory(zip) + 16)
  for (const entry of entries) if (entry.offset + 30 > directoryOffset) refuse(`bad local header for ${entry.name}`)
  checkNoOverlap(entries, zip)
  return entries.map((entry) => {
    const data = entryData(zip, entry, directoryOffset)
    if (data.length !== entry.size) refuse(`${entry.name} is ${data.length} bytes, declared ${entry.size}`)
    if (crc32(data) !== entry.crc) refuse(`checksum mismatch in ${entry.name}`)
    return { name: entry.name, data }
  })
}
