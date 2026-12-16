import { test } from 'node:test'
import { strict as assert } from 'node:assert'
import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { AvatarError } from './avatar-errors.js'
import { loadManifestChecker, parseManifest, validatePack } from './avatar-manifest.js'
import { SchemaChecker } from './avatar-schema.js'
import { buildZip, engineRoot, fixtureDirectory, vectorPackSpecs } from './avatar-test-support.js'
import { readArchive } from './avatar-zip.js'

const checker = loadManifestChecker(resolve(engineRoot, 'standard/avatar-pack.schema.json'))
const filesOf = (specs: ReturnType<typeof vectorPackSpecs>) => new Map(readArchive(buildZip(specs)).map((file) => [file.name, file.data]))

test('the bundled pole_position manifest and the real catalogue manifest satisfy the shipped schema', () => {
  const bundled = readFileSync(resolve(engineRoot, 'packs/pole_position/avatar.json'))
  assert.deepEqual(parseManifest(bundled, checker).summary.kind, 'vector')
  const aether = readArchive(readFileSync(resolve(fixtureDirectory, 'aether-1.0.0.zip')))[0]!
  const { summary } = parseManifest(aether.data, checker)
  assert.deepEqual([summary.id, summary.kind, summary.painter, summary.version], ['aether', 'procedural', 'aether', '1.0.0'])
})

test('the checker implements the schema keywords it relies on', () => {
  const schema = new SchemaChecker({
    type: 'object', required: ['n'], additionalProperties: false,
    properties: { n: { type: 'integer', minimum: 1, maximum: 5 }, s: { type: 'string', pattern: '^a+$', maxLength: 3 }, l: { type: 'array', maxItems: 2, items: { enum: ['x', 'y'] } }, c: { const: 1 } },
    allOf: [{ if: { properties: { c: { const: 1 } }, required: ['c'] }, then: { required: ['s'] } }],
    not: { required: ['forbidden'] },
  })
  assert.deepEqual(schema.validate({ n: 3, s: 'aa', l: ['x'] }), [])
  assert.ok(schema.validate({ n: 0 }).length > 0)
  assert.ok(schema.validate({ n: 6 }).length > 0)
  assert.ok(schema.validate({ n: 1.5 }).length > 0)
  assert.ok(schema.validate({ n: 1, s: 'ab' }).length > 0)
  assert.ok(schema.validate({ n: 1, s: 'aaaa' }).length > 0)
  assert.ok(schema.validate({ n: 1, l: ['z'] }).length > 0)
  assert.ok(schema.validate({ n: 1, l: ['x', 'x', 'x'] }).length > 0)
  assert.ok(schema.validate({ n: 1, extra: true }).length > 0)
  assert.ok(schema.validate({ n: 1, c: 1 }).some((problem) => problem.includes('missing s')), 'if/then')
  assert.deepEqual(schema.validate({ n: 1, c: 1, s: 'a' }), [])
  assert.ok(schema.validate({ s: 'a' }).some((problem) => problem.includes('missing n')))
  assert.throws(() => new SchemaChecker({ type: 'object', format: 'uri' }).validate({}), /not implemented/)
})

function manifestRefused(edit: (text: string) => string, code: string, pattern?: RegExp): void {
  const specs = vectorPackSpecs('night_drive', '1.0.0').map((spec) => (spec.name === 'avatar.json' ? { ...spec, data: edit(String(spec.data)) } : spec))
  assert.throws(() => validatePack(filesOf(specs), checker, { id: 'night_drive', version: '1.0.0' }),
    (error: unknown) => error instanceof AvatarError && error.code === code && (pattern?.test(error.message) ?? true))
}

test('accepts a valid vector pack and refuses manifests that break the standard', () => {
  const summary = validatePack(filesOf(vectorPackSpecs('night_drive', '1.0.0')), checker, { id: 'night_drive', version: '1.0.0' })
  assert.deepEqual([summary.id, summary.kind, summary.version, summary.preview], ['night_drive', 'vector', '1.0.0', 'preview.png'])
  manifestRefused((text) => text.replace('"schemaVersion": 1', '"schemaVersion": 2'), 'needs-newer-software')
  manifestRefused((text) => text.replace('"schemaVersion": 1', '"schemaVersion": 0'), 'manifest')
  manifestRefused((text) => text.replace('"kind": "vector"', '"kind": "sprites"'), 'manifest')
  manifestRefused((text) => text.replace('"primary": "#FFD23F"', '"primary": "yellow"'), 'manifest', /primary/)
  manifestRefused((text) => text.replace('"license":', '"licence":'), 'manifest')
  manifestRefused((text) => text.replace('"file": "parts/nose.json"', '"file": "../nose.json"'), 'manifest')
  manifestRefused((text) => text.replace('"file": "parts/nose.json"', '"file": "parts/absent.json"'), 'manifest', /missing from the archive/)
  manifestRefused((text) => text.replace('"version": "1.0.0",', ''), 'manifest', /version is required/)
  manifestRefused((text) => text.replace('"version": "1.0.0"', '"version": "1.0.1"'), 'manifest', /differs from the catalogue entry/)
  manifestRefused((text) => text.replace('"id": "night_drive"', '"id": "other_pack"'), 'manifest', /differs from the catalogue entry/)
  manifestRefused((text) => text.replace('{', '{ "surprise": 1,'), 'manifest', /unknown field/)
  manifestRefused(() => 'not json', 'manifest', /not valid JSON/)
  manifestRefused(() => `{"x": "${'a'.repeat(17000)}"}`, 'manifest', /exceeds/)
})

test('refuses a pack without avatar.json, with a missing preview or with oversized parts', () => {
  const specs = vectorPackSpecs('night_drive', '1.0.0')
  const expected = { id: 'night_drive', version: '1.0.0' }
  assert.throws(() => validatePack(filesOf(specs.filter((spec) => spec.name !== 'avatar.json')), checker, expected), /avatar.json is missing/)
  assert.throws(() => validatePack(filesOf(specs.filter((spec) => spec.name !== 'preview.png')), checker, expected), /preview preview.png is missing/)
  const bloated = specs.map((spec) => (spec.name === 'parts/eyes.json' ? { ...spec, data: `{"x": "${'a'.repeat(70_000)}"}` } : spec))
  assert.throws(() => validatePack(filesOf(bloated), checker, expected), /exceeds 65536/)
})
