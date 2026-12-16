import { test } from 'node:test'
import { strict as assert } from 'node:assert'
import { compareVersions, isVersion } from './avatar-semver.js'

test('orders semantic versions numerically, not as text', () => {
  assert.equal(compareVersions('1.0.0', '1.0.0'), 0)
  assert.ok(compareVersions('1.0.1', '1.0.0') > 0)
  assert.ok(compareVersions('1.9.0', '1.10.0') < 0)
  assert.ok(compareVersions('2.0.0', '1.99.99') > 0)
  assert.ok(compareVersions('0.0.9', '0.1.0') < 0)
})

test('accepts only major.minor.patch', () => {
  for (const good of ['0.0.0', '1.2.3', '10.20.30']) assert.equal(isVersion(good), true, good)
  for (const bad of ['1.2', '1.2.3-beta', '01.2.3', 'v1.2.3', '', '1.2.3.4', 1, null, '1.2.1234567890']) assert.equal(isVersion(bad), false, String(bad))
  assert.throws(() => compareVersions('1.2', '1.2.0'), /invalid version/)
})
