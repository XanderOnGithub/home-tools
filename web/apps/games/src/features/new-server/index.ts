// Creating and removing servers as ZimaOS apps (Go: games/manage.go and
// deploy.go, decision #66). The browser only ever sends a game and its
// settings; the server builds the container from the game's adapter.
import { api } from '@home-tools/ui/api'
import type { Game } from '@/features/servers'

/** A game's own pictures; 'app' is the ZimaOS app icon. */
export type GameArtKind = 'cover' | 'banner' | 'icon' | 'app'

export type FieldKind = 'text' | 'number' | 'toggle' | 'select' | 'password'

export type Option = { value: string; label: string; help?: string }

/** One setting, described by the game's adapter. Values travel as strings. */
export type Field = {
  key: string
  label: string
  help?: string
  kind: FieldKind
  default?: string
  options?: Option[]
  min?: number
  max?: number // number: largest; text: longest
  required?: boolean
  advanced?: boolean // under "Advanced"
  unit?: string
  pattern_help?: string
  port?: boolean
}

export type CatalogGame = {
  id: Game
  name: string
  tagline: string
  keywords?: string[]
  image: string
  memory_mb: number
  min_memory_mb: number
  fields: Field[]
  /** The game's own pictures in data/games/art (#73). */
  art?: GameArtKind[]
}

export type Catalog = {
  games: CatalogGame[]
  ready: boolean // false: creating is off; reason says why
  reason?: string
  storage?: string // where new servers' files go on the server
}

export type Request = { game: Game; values: Record<string, string> }

export type Review = { server_id: string; rows: { label: string; value: string }[] }

export type StepState = 'pending' | 'running' | 'done' | 'failed' | 'warning'

export type Job = {
  id: string
  server_id: string
  name: string
  steps: { label: string; state: StepState; detail?: string }[]
  done: boolean
  error?: string
  started: string
}

/** A game server on ZimaOS that Home Tools doesn't know yet. */
export type Discovered = { app: string; title: string; game: Game; container?: string; image: string; status: string }

export const getCatalog = () => api.get<Catalog>('/api/catalog')

/** Checks the settings (ZimaOS too, without installing) → what will be made. */
export const checkServer = (req: Request) => api.post<Review>('/api/deploy/check', req)

/** Starts creating it; poll the job. */
export const deployServer = (req: Request) => api.post<Job>('/api/deploy', req)

export const getJob = (id: string) => api.get<Job>(`/api/deploy/${encodeURIComponent(id)}`)

export const getDiscovered = () => api.get<Discovered[]>('/api/discovered')

/** Removes a server Home Tools created. confirm must be its exact name. */
export const removeServer = (id: string, confirm: string, deleteFiles: boolean) =>
  api.del(`/api/servers/${encodeURIComponent(id)}`, { confirm, delete_files: deleteFiles })

/** Every field's starting value: its default, as the server would fill it. */
export function defaults(game: CatalogGame): Record<string, string> {
  return Object.fromEntries(game.fields.map((f) => [f.key, f.default ?? (f.kind === 'toggle' ? 'false' : '')]))
}
