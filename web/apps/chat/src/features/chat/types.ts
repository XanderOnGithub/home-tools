// The chat's shapes, mirroring tools/chat in Go (ActionView, events).

export type ActionState = 'pending' | 'running' | 'done' | 'failed' | 'cancelled' | 'expired'

/** A change waiting for Confirm: everything on it comes from the server. */
export type Action = {
  id: string
  title: string
  details: { label: string; value: string }[]
  warning?: string
  verb: string // the button while it runs: "Restarting"
  area: string // whose tool: games, discord, fitness
  state: ActionState
  result?: string
  expires: string
}

/** One message in the conversation (kept in the page only). */
export type ChatMessage = {
  role: 'user' | 'assistant'
  content: string
  actions: Action[]
  status?: string // assistant, while answering: "Checking the game servers"
  statusArea?: string // whose tool that is
  tags?: string[] // user: the @tools it was for
  used?: string[] // assistant: whose tools it used (each once)
  error?: string
  streaming?: boolean
  shown?: number // with the voice on: how much has been "said" so far
}
