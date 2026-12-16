import { randomBytes, scrypt as scryptCallback, timingSafeEqual } from 'node:crypto'
import { chmod, mkdir, readFile, rename, writeFile } from 'node:fs/promises'
import { dirname } from 'node:path'
import { promisify } from 'node:util'
import { DEFAULT_AVATAR } from './avatar-constants.js'

const scrypt = promisify(scryptCallback)
type Stored = { sleepMinutes: number; homePage: 'bitcoin' | 'miner'; minerEnabled: boolean | null; avatar: string }
export type Settings = Omit<Stored, 'minerEnabled'> & { minerEnabled: boolean; minerAvailable: boolean }
const defaults: Stored = { sleepMinutes: 5, homePage: 'bitcoin', minerEnabled: null, avatar: DEFAULT_AVATAR }
const avatarPattern = /^[a-z][a-z0-9_]{1,31}$/
/** Decides whether an avatar id may be chosen (installed or bundled, renderable on the LCD). */
export type AvatarChoice = (id: string) => Promise<boolean>

export function parsePatch(value: unknown): Partial<Stored> {
  if (!value || typeof value !== 'object' || Array.isArray(value)) throw new Error('invalid settings')
  const data = value as Record<string, unknown>
  if (Object.keys(data).some((key) => !['sleepMinutes', 'homePage', 'minerEnabled', 'avatar'].includes(key))) throw new Error('unknown setting')
  if ('sleepMinutes' in data && (!Number.isInteger(data.sleepMinutes) || (data.sleepMinutes as number) < 0 || (data.sleepMinutes as number) > 60)) throw new Error('invalid sleepMinutes')
  if ('homePage' in data && data.homePage !== 'bitcoin' && data.homePage !== 'miner') throw new Error('invalid homePage')
  if ('minerEnabled' in data && typeof data.minerEnabled !== 'boolean') throw new Error('invalid minerEnabled')
  if ('avatar' in data && (typeof data.avatar !== 'string' || !avatarPattern.test(data.avatar))) throw new Error('invalid avatar')
  return data as Partial<Stored>
}

export async function verifyPassword(password: unknown, encoded: string | undefined): Promise<boolean> {
  if (typeof password !== 'string' || password.length > 1024 || !encoded || !/^[a-f\d]{32}:[a-f\d]{128}$/i.test(encoded)) return false
  const [salt, hash] = encoded.split(':') as [string, string]
  const expected = Buffer.from(hash, 'hex')
  const actual = await scrypt(password, Buffer.from(salt, 'hex'), 64) as Buffer
  return timingSafeEqual(actual, expected)
}

export class SettingsStore {
  private queue: Promise<unknown> = Promise.resolve()
  /** `canChoose` validates avatar ids against the packs that exist; without it only the default is accepted. */
  constructor(private path: string, private statePath: string, private simulatedMiner = false, private canChoose: AvatarChoice = async (id) => id === DEFAULT_AVATAR) {}
  private async read(): Promise<Stored> {
    try {
      const data: unknown = JSON.parse(await readFile(this.path, 'utf8'))
      if (!data || typeof data !== 'object' || Array.isArray(data)) throw new Error('invalid stored settings')
      const record = data as Record<string, unknown>
      const patch = parsePatch(Object.fromEntries(Object.entries(record).filter(([key]) => key !== 'minerEnabled' || record[key] !== null)))
      return { ...defaults, ...patch }
    } catch (error) {
      if ((error as NodeJS.ErrnoException).code === 'ENOENT') return { ...defaults }
      throw error
    }
  }
  private async available(): Promise<boolean> {
    if (this.simulatedMiner) return true
    try {
      const state = JSON.parse(await readFile(this.statePath, 'utf8')) as { controlAvailable?: unknown; updatedAt?: unknown }
      const updated = typeof state.updatedAt === 'string' ? Date.parse(state.updatedAt) : NaN
      const age = Date.now() - updated
      return state.controlAvailable === true && Number.isFinite(age) && age >= -5000 && age <= 120000
    } catch { return false }
  }
  private async view(stored: Stored): Promise<Settings> {
    const minerAvailable = await this.available()
    return { ...stored, minerEnabled: stored.minerEnabled ?? (minerAvailable && !this.simulatedMiner), minerAvailable }
  }
  async get(): Promise<Settings> { await this.queue; return this.view(await this.read()) }
  async patch(input: unknown): Promise<Settings> {
    const patch = parsePatch(input)
    const operation = this.queue.catch(() => {}).then(async () => {
      const current = await this.read()
      if (patch.minerEnabled === true && !await this.available()) throw new Error('miner unavailable')
      if (patch.avatar !== undefined && !await this.canChoose(patch.avatar)) throw new Error('avatar not available')
      const next = { ...current, ...patch }
      await mkdir(dirname(this.path), { recursive: true })
      const temporary = `${this.path}.${randomBytes(8).toString('hex')}.tmp`
      await writeFile(temporary, `${JSON.stringify(next)}\n`, { mode: 0o644 })
      await chmod(temporary, 0o644)
      await rename(temporary, this.path)
      return this.view(next)
    })
    this.queue = operation.catch(() => {})
    return operation
  }
}
