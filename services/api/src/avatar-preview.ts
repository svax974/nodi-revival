import { createHash } from 'node:crypto'
import type { IndexEntry } from './avatar-catalog.js'
import { isDisplayablePng } from './avatar-pack-dir.js'

/** Limits of the catalogue preview downloads (docs/SECURITY.md, "Avatar catalogue"). */
export const PREVIEW_LIMITS = { cacheEntries: 64, failureEntries: 128, failureTtlMs: 60_000, concurrentDownloads: 2 } as const

/** The cache key of a preview: tied to the signed hash, so a new index never reuses stale bytes. */
export function previewKey(entry: IndexEntry): string {
  return `${entry.id}@${entry.version}:${entry.previewSha256 ?? ''}`
}

/**
 * True when `bytes` are exactly the preview the SIGNED index entry describes:
 * its size, its sha256, and a PNG whose IHDR (read from the bytes) is 1 to 2048
 * pixels a side. Unsigned or partly signed entries never verify.
 */
export function matchesSignedPreview(bytes: Buffer, entry: IndexEntry): boolean {
  if (!entry.previewFile || entry.previewSize === undefined || entry.previewSha256 === undefined) return false
  return bytes.length === entry.previewSize
    && createHash('sha256').update(bytes).digest('hex') === entry.previewSha256
    && isDisplayablePng(bytes)
}

/** A least-recently-used map: reading refreshes an entry, a full map drops the oldest. */
export class Lru<V> {
  private readonly entries = new Map<string, V>()
  constructor(private readonly capacity: number) {}

  get(key: string): V | undefined {
    const value = this.entries.get(key)
    if (value === undefined) return undefined
    this.entries.delete(key)
    this.entries.set(key, value)
    return value
  }

  set(key: string, value: V): void {
    this.entries.delete(key)
    this.entries.set(key, value)
    while (this.entries.size > this.capacity) this.entries.delete(this.entries.keys().next().value as string)
  }

  delete(key: string): void { this.entries.delete(key) }
  get size(): number { return this.entries.size }
}

/**
 * Serves catalogue previews to anonymous readers without letting them drive
 * downloads: verified bytes are cached (LRU), one fetch per key is shared by all
 * concurrent readers, a failure is remembered for a short time (negative cache),
 * and at most two downloads run at once. Every byte served matched the signed
 * index entry (`matchesSignedPreview`); nothing unverified is ever kept.
 */
export class PreviewStore {
  private readonly cache = new Lru<Buffer>(PREVIEW_LIMITS.cacheEntries)
  private readonly failures = new Lru<number>(PREVIEW_LIMITS.failureEntries)
  private readonly inflight = new Map<string, Promise<Buffer | null>>()
  private readonly waiting: Array<() => void> = []
  private running = 0

  constructor(private readonly fetchBytes: (entry: IndexEntry) => Promise<Buffer>, private readonly now: () => number = Date.now) {}

  /** Cached bytes, with no network access. */
  peek(entry: IndexEntry): Buffer | null { return this.cache.get(previewKey(entry)) ?? null }

  /** The verified preview of `entry`, from the cache or one shared download; null when it cannot be had. */
  get(entry: IndexEntry): Promise<Buffer | null> {
    const key = previewKey(entry)
    const cached = this.cache.get(key)
    if (cached) return Promise.resolve(cached)
    const failedAt = this.failures.get(key)
    if (failedAt !== undefined) {
      if (this.now() - failedAt < PREVIEW_LIMITS.failureTtlMs) return Promise.resolve(null)
      this.failures.delete(key)
    }
    const pending = this.inflight.get(key)
    if (pending) return pending
    const started = this.download(entry, key).finally(() => this.inflight.delete(key))
    this.inflight.set(key, started)
    return started
  }

  private async download(entry: IndexEntry, key: string): Promise<Buffer | null> {
    await this.acquire()
    try {
      const bytes = await this.fetchBytes(entry)
      if (matchesSignedPreview(bytes, entry)) { this.cache.set(key, bytes); return bytes }
    } catch { /* remembered below */ } finally { this.release() }
    this.failures.set(key, this.now())
    return null
  }

  private acquire(): Promise<void> {
    if (this.running < PREVIEW_LIMITS.concurrentDownloads) { this.running += 1; return Promise.resolve() }
    return new Promise((resolve) => this.waiting.push(resolve))
  }

  private release(): void {
    const next = this.waiting.shift()
    if (next) next() // the slot passes to the next waiter
    else this.running -= 1
  }
}
