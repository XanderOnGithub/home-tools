// POST /api/chat answers with Server-Sent Events. EventSource can only
// GET, so this reads the stream with fetch and splits it into events.
import { ApiError } from '@home-tools/ui/api'
import type { Action, ChatMessage } from './types'

export type ChatEvent =
  | { type: 'token'; text: string }
  | { type: 'tool'; label: string; area: string }
  | { type: 'action'; action: Action }
  | { type: 'error'; message: string }
  | { type: 'reset' }
  | { type: 'done' }

/** What the model is sent: text only, with how each card went. */
function forModel(m: ChatMessage): { role: string; content: string } {
  const notes = m.actions.map((a) => `[Card "${a.title}": ${a.state}${a.result ? `, ${a.result}` : ''}]`)
  return { role: m.role, content: [m.content, ...notes].filter(Boolean).join('\n') }
}

export async function streamChat(
  user: string,
  messages: ChatMessage[],
  tags: string[],
  signal: AbortSignal,
  on: (e: ChatEvent) => void,
): Promise<void> {
  let res: Response
  try {
    res = await fetch('/api/chat', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ user, messages: messages.map(forModel), ...(tags.length ? { tags } : {}) }),
      signal,
    })
  } catch (e) {
    if (signal.aborted) throw e
    throw new ApiError(0, "Couldn't reach the server. Check that it's running.")
  }
  if (!res.ok || !res.body) {
    const data = await res.json().catch(() => null)
    throw new ApiError(res.status, data?.error ?? 'Something went wrong.')
  }

  const reader = res.body.pipeThrough(new TextDecoderStream()).getReader()
  let buffer = ''
  for (;;) {
    const { value, done } = await reader.read()
    if (done) return
    buffer += value
    let end: number
    while ((end = buffer.indexOf('\n\n')) >= 0) {
      const block = buffer.slice(0, end)
      buffer = buffer.slice(end + 2)
      let type = 'message'
      let data = ''
      for (const line of block.split('\n')) {
        if (line.startsWith('event: ')) type = line.slice(7)
        else if (line.startsWith('data: ')) data += line.slice(6)
      }
      const payload = data ? JSON.parse(data) : {}
      if (type === 'action') on({ type, action: payload })
      else on({ type, ...payload } as ChatEvent)
    }
  }
}
