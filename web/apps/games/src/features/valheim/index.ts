// Valheim control (Go: tools/games/valheim.go, mods.go, appsettings.go,
// steam.go, thunderstore.go): the admin, ban and permitted lists, mods
// from Thunderstore, worlds and the app's settings. File changes are
// backed up first and apply on the next restart; app settings restart
// the server when saved (the page asks first).
import { api } from '@home-tools/ui/api'
import type { Change } from '@/features/addons'

export type ListKey = 'admins' | 'banned' | 'permitted'
export type Person = { id: string; name?: string }
export type World = { name: string; size: number; modified: string }
export type WorldBackup = { file: string; size: number; modified: string }

export type Overview = {
  files: boolean
  files_hint?: string
  writable: boolean
  writable_hint?: string
  lists: Record<ListKey, Person[]>
  worlds: World[]
  backups: WorldBackup[]
  restart_needed: boolean
}

export type Package = {
  full_name: string
  owner: string
  name: string
  description: string
  icon?: string
  version: string
  downloads: number
  updated: string
  categories: string[]
  dependencies: string[]
  url: string
  deprecated?: boolean
}

export type Mod = {
  full_name?: string
  file: string
  version?: string
  size: number
  package?: Package
  update?: string
  needed_by?: string[]
}

export type Mods = {
  enabled: boolean
  writable: boolean
  writable_hint?: string
  items: Mod[]
  store_error?: string
  restart_needed: boolean
}

export type ModHit = Package & { installed: boolean }

export type Settings = {
  mods: boolean
  world: string
  preset: string
  modifiers: Record<string, string>
  keys: string[]
}

export type AppCopy = { id: string; at: string; label: string; app: string }

export type SettingsView = { available: boolean; hint?: string; app?: string; settings?: Settings; history: AppCopy[] }

const base = (id: string) => `/api/servers/${encodeURIComponent(id)}`

export const getValheim = (id: string) => api.get<Overview>(`${base(id)}/valheim`)

export const addTo = (id: string, list: ListKey, player: string) =>
  api.put<Change>(`${base(id)}/valheim/lists/${list}/${encodeURIComponent(player)}`, undefined)

export const removeFrom = (id: string, list: ListKey, player: string) =>
  api.del<Change>(`${base(id)}/valheim/lists/${list}/${encodeURIComponent(player)}`, undefined)

export const resolveSteam = (q: string) => api.get<Person>(`/api/steam/resolve?${new URLSearchParams({ q })}`)

export const avatarUrl = (steamId: string) => `/api/steam/${encodeURIComponent(steamId)}/avatar`

export const backupUrl = (id: string, file: string) => `${base(id)}/valheim/backups/${encodeURIComponent(file)}`

export const getMods = (id: string) => api.get<Mods>(`${base(id)}/mods`)

export const searchMods = (id: string, q: string, offset = 0) =>
  api.get<{ hits: ModHit[]; total: number }>(`${base(id)}/mods/search?${new URLSearchParams({ q, offset: String(offset) })}`)

export const addMod = (id: string, pkg: string) => api.post<Change>(`${base(id)}/mods`, { package: pkg })

export const removeMod = (id: string, file: string) => api.del<Change>(`${base(id)}/mods`, { file })

export const modIcon = (u?: string | null) => (u ? `/api/thunderstore/icon?${new URLSearchParams({ u })}` : null)

export const getSettings = (id: string) => api.get<SettingsView>(`${base(id)}/valheim/settings`)

export const saveSettings = (id: string, s: Settings) => api.put<{ changed: string[] }>(`${base(id)}/valheim/settings`, s)

export const undoSettings = (id: string, copy: string) =>
  api.post<{ changed: string[] }>(`${base(id)}/valheim/settings/${encodeURIComponent(copy)}/undo`, undefined)

export const LISTS: { key: ListKey; label: string; empty: string; help: string }[] = [
  { key: 'admins', label: 'Admins', empty: 'No admins yet.', help: 'Admins can kick, ban and use the server console (F5).' },
  { key: 'permitted', label: 'Whitelist', empty: 'Nobody on the whitelist: anyone with the password can join.', help: 'When anyone is on it, only they can join.' },
  { key: 'banned', label: 'Banned', empty: 'Nobody is banned.', help: 'Banned players can’t join.' },
]

/** Valheim's world modifiers, as the game's world menu names them. */
export const PRESETS: [string, string][] = [
  ['', 'Normal (default)'],
  ['casual', 'Casual'],
  ['easy', 'Easy'],
  ['hard', 'Hard'],
  ['hardcore', 'Hardcore'],
  ['immersive', 'Immersive'],
  ['hammer', 'Hammer mode'],
]

export const MODIFIERS: { key: string; label: string; options: [string, string][] }[] = [
  { key: 'combat', label: 'Combat', options: [['', 'Normal'], ['veryeasy', 'Very easy'], ['easy', 'Easy'], ['hard', 'Hard'], ['veryhard', 'Very hard']] },
  { key: 'deathpenalty', label: 'Death penalty', options: [['', 'Normal'], ['casual', 'Casual'], ['veryeasy', 'Very easy'], ['easy', 'Easy'], ['hard', 'Hard'], ['hardcore', 'Hardcore']] },
  { key: 'resources', label: 'Resources', options: [['muchless', 'Much less'], ['less', 'Less'], ['', 'Normal'], ['more', 'More'], ['muchmore', 'Much more'], ['most', 'Most']] },
  { key: 'raids', label: 'Raids', options: [['none', 'None'], ['muchless', 'Much less'], ['less', 'Less'], ['', 'Normal'], ['more', 'More'], ['muchmore', 'Much more']] },
  { key: 'portals', label: 'Portals', options: [['casual', 'Anything goes'], ['', 'Normal'], ['hard', 'No boss portals'], ['veryhard', 'No portals']] },
]

export const KEYS: [string, string, string][] = [
  ['nobuildcost', 'No build cost', 'Building is free.'],
  ['playerevents', 'Raids follow players', 'Raids depend on each player’s progress, not the world’s.'],
  ['passivemobs', 'Passive enemies', 'Enemies don’t attack unless provoked.'],
  ['nomap', 'No map', 'Nobody can open the map.'],
]
