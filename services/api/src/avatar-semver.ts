/** Semantic versions of avatar packs: strictly `major.minor.patch`, as the standard's schema requires. */
const pattern = /^(0|[1-9]\d{0,8})\.(0|[1-9]\d{0,8})\.(0|[1-9]\d{0,8})$/

export function isVersion(value: unknown): value is string {
  return typeof value === 'string' && pattern.test(value)
}

/** Negative when a < b, zero when equal, positive when a > b. Throws on a malformed version. */
export function compareVersions(a: string, b: string): number {
  const left = pattern.exec(a), right = pattern.exec(b)
  if (!left || !right) throw new Error(`invalid version: ${!left ? a : b}`)
  for (let index = 1; index <= 3; index += 1) {
    const difference = Number(left[index]) - Number(right[index])
    if (difference !== 0) return difference
  }
  return 0
}
