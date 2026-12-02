// The Discord tool's settings and the bot's state (Go: tools/discord,
// decision #42).
import { api } from '@home-tools/ui/api'
import type { ProfileColor } from '@home-tools/ui/profiles/types'

/** A game server's live status, kept in one Discord message. */
export type StatusBoard = { server_id: string; channel_id: string }

/** May start, stop and restart servers and edit whitelists. name is just a label. */
export type VerifiedUser = { user_id: string; name: string }

/** One poll: a question and its answers (Discord: 300 / 55 characters, 2–10 answers). */
export type PollQuestion = { question: string; answers: string[]; multi?: boolean }

/** A named set of questions that can be switched on or off (decision #47). */
export type PollPack = { name: string; enabled: boolean; questions: PollQuestion[] }

/** A poll every few days at a set time (decision #44), drawn from the packs that are on. */
export type PollFeature = {
  enabled: boolean
  channel_id: string
  every_days: number // 1–7
  post_at: string // "18:00", the server's local time
  duration_hours: number // how long votes stay open
  packs: PollPack[]
}

/**
 * A question's key in the bot's record of asked polls (poll_asked): the
 * same as PollQuestion.key in tools/discord/model.go.
 */
export const pollKey = (q: PollQuestion) => [q.question, ...q.answers].join('\x1f')

/** The bot's custom status: a new phrase every hour (decision #45). */
export type StatusFeature = {
  enabled: boolean
  live_games: boolean // now and then show who's playing instead
  phrases: string[] // "{name}" becomes the day's name
}

/** Optional parts of the bot, each with an on/off switch. */
export type Features = { poll: PollFeature; blob: { enabled: boolean }; status: StatusFeature }

/** config.json: everything this page edits. */
export type Config = {
  revision: number // a save must send the revision it was based on (409 otherwise)
  status_boards: StatusBoard[]
  verified: VerifiedUser[]
  names: string[]
  features: Features
}

/** Discord's poll limits, mirrored from tools/discord/model.go. */
export const POLL_LIMITS = { question: 300, answer: 55, answers: 10 }

/** Discord's custom status limit. */
export const STATUS_MAX = 128

export type Persona = { name: string; color: ProfileColor; date: string }

export type Channel = { id: string; name: string; can_post: boolean }
export type Guild = { id: string; name: string; channels: Channel[] }

/** Someone unverified who tried a verified-only command. */
export type AccessRequest = { user_id: string; name: string; command: string; at: string }

export type GameServer = { id: string; name: string; game: string; whitelist: boolean }

/** The bot's connection, today's persona, and lists for the pickers. */
export type BotView = {
  connected: boolean
  error?: string
  user?: string
  invite_url?: string
  guilds: Guild[]
  persona: Persona
  requests: AccessRequest[]
  next_poll?: string // when the next poll goes out; missing = poll off
  poll_asked: Record<string, string> // asked this round: pollKey → date (YYYY-MM-DD)
  status?: string // the bot's custom status right now
  servers: GameServer[]
  servers_error?: string
}

export const getConfig = () => api.get<Config>('/api/config')
export const saveConfig = (c: Config) => api.put<Config>('/api/config', c)
export const getBot = () => api.get<BotView>('/api/bot')
export const postPollNow = () => api.post<void>('/api/poll', undefined)

/** A message and/or poll to post from the Send page (decision #59). */
export type Post = {
  channel_id: string
  message?: string
  everyone?: boolean // ping @everyone
  poll?: PollQuestion & { duration_hours: number }
}

/** Discord's message limit. */
export const MESSAGE_MAX = 2000

/** Posts it now; answers with a link to the message in Discord. */
export const sendPost = (p: Post) => api.post<{ url: string }>('/api/send', p)
/** Forgets which of a pack's questions were asked, so all can come up again. */
export const resetPollPack = (pack: string) => api.post<void>('/api/poll/reset', { pack })
/** Someone in the bot's Discord servers (decision #61). */
export type Member = { user_id: string; name: string; username: string }

/** People whose username or nickname starts with q, in every server the bot is in (≤ 10). */
export const searchMembers = (q: string) => api.get<Member[]>(`/api/members?${new URLSearchParams({ q })}`)

/** Their Discord picture, through our server (404 when there's none). */
export const memberAvatar = (userId: string) => `/api/members/${encodeURIComponent(userId)}/avatar`

export const dismissRequest = (userId: string) => api.del(`/api/requests/${encodeURIComponent(userId)}`)

/** Today's avatar, exactly as Discord gets it. */
export const PERSONA_GIF = '/api/persona.gif'

/** A Discord ID (snowflake): 17–20 digits. */
export const isSnowflake = (s: string) => /^[0-9]{17,20}$/.test(s)

/** Today's avatar at rest (for reduced motion). */
export const PERSONA_PNG = '/api/persona.png'

/** "just now", "5 min ago", "3 h ago", "2 days ago". */
export function ago(iso: string, now = Date.now()): string {
  const min = Math.floor((now - Date.parse(iso)) / 60000)
  if (min < 1) return 'just now'
  if (min < 60) return `${min} min ago`
  const h = Math.floor(min / 60)
  if (h < 24) return `${h} h ago`
  const days = Math.floor(h / 24)
  return days === 1 ? 'yesterday' : `${days} days ago`
}
