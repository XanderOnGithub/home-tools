// Plugins, mods, datapacks, the resource pack and server.properties of a
// Minecraft server (Go: tools/games/content*.go, properties.go,
// backup.go; decision #70). Every change is backed up first and applies
// on the next restart.
import { api } from '@home-tools/ui/api'

export type Platform = {
  software: 'paper' | 'purpur' | 'fabric' | 'forge' | 'neoforge' | 'vanilla'
  version?: string
  kind?: 'plugin' | 'mod'
  loaders?: string[]
}

export type Project = { id: string; slug: string; title: string; description: string; icon_url: string }

export type Item = {
  file: string
  kind: 'plugin' | 'mod' | 'datapack'
  size: number
  project?: Project
  version?: string
  update?: { version_id: string; version: string }
}

export type Content = {
  platform: Platform
  files: boolean
  files_hint?: string
  writable: boolean
  writable_hint?: string
  items: Item[]
  resource_pack?: { url: string; project?: Project; version?: string }
  modrinth_error?: string
  restart_needed: boolean
}

export type Kind = 'plugin' | 'mod' | 'datapack' | 'resourcepack'

export type Hit = {
  project_id: string
  slug: string
  title: string
  description: string
  author: string
  icon_url: string
  downloads: number
  display_categories: string[] | null
  installed: boolean
}

export type Change = { changed: string[]; backup?: string; restart_needed: boolean }

export type Backup = { id: string; at: string; label: string; saved: string[]; added: string[] }

export type PropField = {
  key: string
  label: string
  help?: string
  kind: 'text' | 'bool' | 'int' | 'select'
  options?: string[]
  min?: number
  max?: number
  group: string
  value: string
  locked?: boolean
}

export type Properties = { fields: PropField[]; other: PropField[]; writable: boolean; writable_hint?: string }

const base = (id: string) => `/api/servers/${encodeURIComponent(id)}`

export const getContent = (id: string) => api.get<Content>(`${base(id)}/content`)

export const search = (id: string, kind: Kind, q: string, offset = 0) =>
  api.get<{ hits: Hit[]; total: number; platform: Platform }>(
    `${base(id)}/content/search?${new URLSearchParams({ kind, q, offset: String(offset) })}`,
  )

export const install = (id: string, kind: Kind, project: string) => api.post<Change>(`${base(id)}/content`, { kind, project })

export const update = (id: string, kind: Kind, file: string) => api.post<Change>(`${base(id)}/content/update`, { kind, file })

export const remove = (id: string, kind: Kind, file = '') =>
  api.del<Change>(`${base(id)}/content`, kind === 'resourcepack' ? { kind } : { kind, file })

export const getBackups = (id: string) => api.get<Backup[]>(`${base(id)}/backups`)

export const restore = (id: string, backup: string) => api.post<Change>(`${base(id)}/backups/${encodeURIComponent(backup)}/restore`, undefined)

export const getProperties = (id: string) => api.get<Properties>(`${base(id)}/properties`)

export const saveProperties = (id: string, values: Record<string, string>) => api.put<Change>(`${base(id)}/properties`, { values })

/** Our copy of a Modrinth icon (the page may only load from this server). */
export const iconUrl = (u?: string | null) => (u ? `/api/modrinth/icon?${new URLSearchParams({ u })}` : null)

export const SOFTWARE: Record<Platform['software'], string> = {
  paper: 'Paper',
  purpur: 'Purpur',
  fabric: 'Fabric',
  forge: 'Forge',
  neoforge: 'NeoForge',
  vanilla: 'Vanilla',
}

/** "1.2 M", "34 k", "812". */
export function compact(n: number): string {
  return new Intl.NumberFormat(undefined, { notation: 'compact', maximumFractionDigits: 1 }).format(n)
}

/** "Nov 29, 9:14 PM". */
export function when(iso: string): string {
  return new Date(iso).toLocaleString(undefined, { month: 'short', day: 'numeric', hour: 'numeric', minute: '2-digit' })
}
