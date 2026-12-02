// The tools this server runs. Optional ones (the chat, decision #74)
// are only mounted when configured, so the switcher and the Home Tools
// page ask once (GET /api/tools, answered by every tool) and leave out
// what isn't there. Until the answer comes, and if it fails, only the
// always-on tools show.
import { TOOLS, type Tool } from '../tools'

let mounted = $state<string[]>([])
let asked = false

/** TOOLS without optional tools this server doesn't run. Reactive. */
export function availableTools(): Tool[] {
  if (!asked) {
    asked = true
    fetch('/api/tools')
      .then((res) => (res.ok ? res.json() : []))
      .then((names: unknown) => {
        if (Array.isArray(names)) mounted = names.filter((n) => typeof n === 'string')
      })
      .catch(() => {})
  }
  return TOOLS.filter((t) => !t.optional || mounted.includes(t.id))
}
