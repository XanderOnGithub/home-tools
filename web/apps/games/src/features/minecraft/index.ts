// Minecraft control (Go: tools/games/minecraft.go, decision #69): who's an
// operator, whitelisted or banned, the world's settings, and actions on
// players. Every change is an RCON command, as if typed in the console.
import { api } from '@home-tools/ui/api'
import type { Server } from '@/features/servers'

export type McPlayer = {
  name: string
  uuid?: string
  level?: number // operators: 1–4
  reason?: string // bans
  by?: string
  since?: string // "2026-11-29 18:00:00 -0500"
  expires?: string // "forever" or a time
}

export type McRule = { key: string; label: string; kind: 'bool' | 'int'; value: string }

export type Difficulty = 'peaceful' | 'easy' | 'normal' | 'hard'

export type McWorld = { difficulty?: Difficulty; time: number; rules: McRule[] }

/** null lists = unknown (the server's folder isn't readable here). */
export type McOverview = {
  files: boolean
  files_hint?: string
  live: boolean // RCON answered: changes work
  whitelist?: { enabled: boolean | null; players: McPlayer[] }
  ops: McPlayer[] | null
  bans: McPlayer[] | null
  world?: McWorld
}

export type PlayerAction = 'op' | 'deop' | 'whitelist' | 'unwhitelist' | 'ban' | 'pardon' | 'kick' | 'gamemode'
export type GameMode = 'survival' | 'creative' | 'adventure' | 'spectator'

export type WorldChange =
  | { whitelist: boolean }
  | { difficulty: Difficulty }
  | { time: 'day' | 'noon' | 'night' | 'midnight' }
  | { weather: 'clear' | 'rain' | 'thunder' }
  | { rule: { key: string; value: string } }
  | { save: true }

const base = (id: string) => `/api/servers/${encodeURIComponent(id)}`

export const getMinecraft = (id: string) => api.get<McOverview>(`${base(id)}/minecraft`)

/** Answers with the game's own words ("Made Steve a server operator"). */
export const playerAction = (id: string, player: string, action: PlayerAction, extra: { reason?: string; mode?: GameMode } = {}) =>
  api.post<{ output: string }>(`${base(id)}/players/${encodeURIComponent(player)}`, { action, ...extra })

export const changeWorld = (id: string, change: WorldChange) => api.post<{ output: string }>(`${base(id)}/minecraft`, change)

/** Renames the server in Home Tools only; answers with the server. */
export const renameServer = (id: string, name: string) => api.put<Server>(`${base(id)}/name`, { name })

/** Minecraft's username rule (the server checks it too). */
export const PLAYER_NAME = /^[A-Za-z0-9_]{3,16}$/

export const MODES: { mode: GameMode; label: string }[] = [
  { mode: 'survival', label: 'Survival' },
  { mode: 'creative', label: 'Creative' },
  { mode: 'adventure', label: 'Adventure' },
  { mode: 'spectator', label: 'Spectator' },
]

/** "Nov 29" from Minecraft's "2026-11-29 18:00:00 -0500"; '' when it can't tell. */
export function shortDate(mc?: string): string {
  const m = mc?.match(/^(\d{4})-(\d{2})-(\d{2})/)
  if (!m) return ''
  const d = new Date(Number(m[1]), Number(m[2]) - 1, Number(m[3]))
  return d.toLocaleDateString(undefined, { month: 'short', day: 'numeric' })
}

/** Where the sun is: "Morning", "Noon", "Evening", "Night", from ticks (0 = 6 am). */
export function partOfDay(ticks: number): string {
  if (ticks < 0) return ''
  if (ticks < 4000) return 'Morning'
  if (ticks < 8000) return 'Midday'
  if (ticks < 12000) return 'Afternoon'
  if (ticks < 13000) return 'Sunset'
  if (ticks < 23000) return 'Night'
  return 'Sunrise'
}
