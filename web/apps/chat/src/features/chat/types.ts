// The chat's shapes, mirroring tools/chat in Go (ActionView, events).

export type ActionState = 'pending' | 'running' | 'done' | 'failed' | 'cancelled' | 'expired'

/** A change waiting for Confirm: everything on it comes from the server. */
export type Action = {
  id: string
  title: string
  details: { label: string; value: string }[]
  warning?: string
  verb: string // the button while it runs: "Restarting"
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
  error?: string
  streaming?: boolean
  shown?: number // with the voice on: how much has been "said" so far
}
