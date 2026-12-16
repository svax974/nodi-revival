import { readFileSync } from 'node:fs'
import { AvatarError } from './avatar-errors.js'
import { type Json, SchemaChecker } from './avatar-schema.js'
import { isVersion } from './avatar-semver.js'

/** Limits of the standard (docs/AVATAR_STANDARD.md sections 1 and 7). */
export const PACK_LIMITS = { manifestBytes: 16 << 10, partBytes: 64 << 10, packBytesWithoutSounds: 1 << 20, soundBytes: 200 << 10 } as const
export const SUPPORTED_SCHEMA_VERSION = 1

export interface PackSummary {
  id: string
  name: string
  description: string
  version: string
  kind: 'vector' | 'procedural'
  painter?: string
  preview?: string
}

type Manifest = { [key: string]: Json }
const soundExtension = /\.(wav|ogg)$/

export function loadManifestChecker(schemaPath: string): SchemaChecker {
  return new SchemaChecker(JSON.parse(readFileSync(schemaPath, 'utf8')) as { [key: string]: Json })
}

function fail(reason: string): never { throw new AvatarError('manifest', reason) }

/** Parses `avatar.json` and checks it against the schema; returns the manifest and its summary. */
export function parseManifest(bytes: Buffer, checker: SchemaChecker): { manifest: Manifest; summary: PackSummary } {
  if (bytes.length > PACK_LIMITS.manifestBytes) fail(`avatar.json exceeds ${PACK_LIMITS.manifestBytes} bytes`)
  let value: Json
  try { value = JSON.parse(bytes.toString('utf8')) as Json } catch { return fail('avatar.json is not valid JSON') }
  if (typeof value !== 'object' || value === null || Array.isArray(value)) return fail('avatar.json is not an object')
  const version = value.schemaVersion
  if (typeof version === 'number' && Number.isInteger(version) && version > SUPPORTED_SCHEMA_VERSION) throw new AvatarError('needs-newer-software', `schemaVersion ${version}`)
  const problems = checker.validate(value)
  if (problems.length > 0) fail(problems.slice(0, 3).join('; '))
  if (!isVersion(value.version)) fail('version is required and must be major.minor.patch')
  const procedural = value.procedural as { painter?: string } | undefined
  return {
    manifest: value,
    summary: {
      id: value.id as string, name: value.name as string, description: typeof value.description === 'string' ? value.description : '',
      version: value.version, kind: value.kind as 'vector' | 'procedural',
      ...(procedural?.painter ? { painter: procedural.painter } : {}),
      ...(typeof value.preview === 'string' ? { preview: value.preview } : {}),
    },
  }
}

function checkFile(files: Map<string, Buffer>, name: string, limit: number, what: string): Buffer {
  const data = files.get(name)
  if (!data) return fail(`${what} ${name} is missing from the archive`)
  if (data.length > limit) fail(`${what} ${name} exceeds ${limit} bytes`)
  return data
}

function checkReferencedFiles(manifest: Manifest, files: Map<string, Buffer>): void {
  const vector = manifest.vector as { parts?: Array<{ file: string }> } | undefined
  for (const part of vector?.parts ?? []) {
    try { JSON.parse(checkFile(files, part.file, PACK_LIMITS.partBytes, 'part').toString('utf8')) } catch (error) {
      if (error instanceof AvatarError) throw error
      fail(`part ${part.file} is not valid JSON`)
    }
  }
  for (const [slot, file] of Object.entries((manifest.sounds ?? {}) as Record<string, string>)) {
    if (!soundExtension.test(file)) fail(`sound ${slot} must be a .wav or .ogg file`)
    checkFile(files, file, PACK_LIMITS.soundBytes, 'sound')
  }
  const total = [...files].filter(([name]) => !name.startsWith('sounds/')).reduce((sum, [, data]) => sum + data.length, 0)
  if (total > PACK_LIMITS.packBytesWithoutSounds) fail(`pack is ${total} bytes without sounds, limit ${PACK_LIMITS.packBytesWithoutSounds}`)
}

/**
 * Validates an extracted pack against the standard's manifest schema and
 * limits. Cross-references the schema cannot express (expression ids, polygon
 * bounds) are checked by the screen agent's loader, which keeps the previous
 * pack when it refuses one (docs/FACE_SCREEN.md).
 */
export function validatePack(files: Map<string, Buffer>, checker: SchemaChecker, expected: { id: string; version: string }): PackSummary {
  const bytes = files.get('avatar.json')
  if (!bytes) return fail('avatar.json is missing at the root of the archive')
  const { manifest, summary } = parseManifest(bytes, checker)
  if (summary.id !== expected.id) fail(`manifest id ${summary.id} differs from the catalogue entry ${expected.id}`)
  if (summary.version !== expected.version) fail(`manifest version ${summary.version} differs from the catalogue entry ${expected.version}`)
  const preview = summary.preview
  if (preview !== undefined && !files.has(preview)) fail(`preview ${preview} is missing from the archive`)
  checkReferencedFiles(manifest, files)
  return summary
}
