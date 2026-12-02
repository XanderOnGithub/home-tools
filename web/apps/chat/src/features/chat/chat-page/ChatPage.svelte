<!--
  The conversation (decision #74). Ask about workouts, game servers or the
  Discord bot; lookups happen straight away, and anything that changes
  something shows up as a card that waits for your Confirm. Nothing is
  saved: the page keeps the conversation and sends it with each message,
  and New chat (or a reload) starts over.
-->
<script lang="ts">
  import { tick } from 'svelte'
  import { api } from '@home-tools/ui/api'
  import { Banner } from '@home-tools/ui/components/banner'
  import { PageHeader } from '@home-tools/ui/components/page-header'
  import type { Profile } from '@home-tools/ui/profiles/types'
  import { ToolMascot } from '@home-tools/ui/tool-mascot'
  import { toolById } from '@home-tools/ui/tools'
  import { ChatMessage } from '../chat-message'
  import { Composer } from '../composer'
  import { streamChat } from '../stream'
  import type { Action, ChatMessage as Message } from '../types'

  let { profile }: { profile: Profile } = $props()

  const chat = toolById('chat')!
  const SUGGESTIONS = ["Who's on the game servers?", "What's my workout today?", 'Is the Discord bot online?', 'Restart the Minecraft server']

  let messages = $state<Message[]>([])
  let busy = $state(false)
  let controller: AbortController | null = null
  let input = $state<HTMLTextAreaElement>()
  let status = $state<{ model: string; ready: boolean; error?: string } | null>(null)

  api
    .get<{ model: string; ready: boolean; error?: string }>('/api/status')
    .then((s) => (status = s))
    .catch(() => {})

  // Follow the answer as it streams, unless you've scrolled up to read.
  function nearBottom() {
    return innerHeight + scrollY >= document.documentElement.scrollHeight - 160
  }
  async function follow(stick: boolean) {
    await tick()
    if (stick) scrollTo({ top: document.documentElement.scrollHeight })
  }

  async function send(text: string) {
    messages.push({ role: 'user', content: text, actions: [] })
    messages.push({ role: 'assistant', content: '', actions: [], streaming: true })
    const reply = messages[messages.length - 1]
    const history = messages.slice(0, -1)
    busy = true
    controller = new AbortController()
    follow(true)
    try {
      await streamChat(profile.id, history, controller.signal, (e) => {
        const stick = nearBottom()
        if (e.type === 'token') {
          reply.content += e.text
          reply.status = undefined
        } else if (e.type === 'tool') reply.status = e.label
        else if (e.type === 'action') reply.actions.push(e.action)
        else if (e.type === 'error') reply.error = e.message
        follow(stick)
      })
    } catch (e) {
      if (!controller.signal.aborted) reply.error = e instanceof Error ? e.message : 'Something went wrong.'
    } finally {
      reply.streaming = false
      if (!reply.content && reply.actions.length === 0 && !reply.error) reply.content = controller.signal.aborted ? 'Stopped.' : '…'
      busy = false
      controller = null
      input?.focus()
    }
  }

  function updateAction(updated: Action) {
    for (const m of messages) {
      const i = m.actions.findIndex((a) => a.id === updated.id)
      if (i >= 0) m.actions[i] = updated
    }
  }

  function newChat() {
    controller?.abort()
    messages = []
    input?.focus()
  }
</script>

<div class="page chat">
  <PageHeader title="Chat" description="Nothing here is saved.">
    {#snippet actions()}
      {#if messages.length > 0}
        <button type="button" class="btn btn-secondary" onclick={newChat}>New chat</button>
      {/if}
    {/snippet}
  </PageHeader>

  {#if status && !status.ready}
    <Banner tone="warning" title="The chat model isn't ready">{status.error}</Banner>
  {/if}

  {#if messages.length === 0}
    <section class="welcome" aria-labelledby="welcome-title">
      <span class="hero-mascot" data-accent={chat.color}><ToolMascot tool={chat} bob /></span>
      <h2 id="welcome-title">What can I help with, {profile.name}?</h2>
      <p>Ask about your workouts, the game servers or the Discord bot. Anything that changes something waits for your OK.</p>
      <ul class="suggestions">
        {#each SUGGESTIONS as s (s)}
          <li><button type="button" class="btn btn-secondary" onclick={() => send(s)} disabled={busy}>{s}</button></li>
        {/each}
      </ul>
    </section>
  {:else}
    <ol class="messages" aria-live="polite">
      {#each messages as message, i (i)}
        <ChatMessage {message} {profile} onaction={updateAction} />
      {/each}
    </ol>
  {/if}

  <div class="dock">
    <Composer {busy} onsend={send} onstop={() => controller?.abort()} bind:input />
    {#if status?.model}<p class="model">{status.model} runs on your server and can be wrong.</p>{/if}
  </div>
</div>

<style>
  .chat {
    max-width: var(--content-medium);
    min-height: calc(100dvh - 10rem);
    margin-inline: auto;
  }

  .welcome {
    display: flex;
    flex: 1;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: var(--space-3);
    padding-block: var(--space-6);
    text-align: center;
  }

  .hero-mascot {
    width: clamp(4.5rem, 20vw, 7rem);
    margin-top: var(--space-5);
    margin-bottom: var(--space-2);
  }

  .welcome h2 {
    margin: 0;
    font-size: var(--text-xl);
  }

  .welcome p {
    max-width: 28rem;
    margin: 0;
    color: var(--color-text-muted);
  }

  .suggestions {
    display: flex;
    flex-wrap: wrap;
    justify-content: center;
    gap: var(--space-2);
    max-width: 34rem;
    margin: var(--space-3) 0 0;
    padding: 0;
    list-style: none;
  }

  .messages {
    display: flex;
    flex: 1;
    flex-direction: column;
    gap: var(--space-5);
    margin: 0;
    padding: 0;
    list-style: none;
  }

  /* The box stays at the bottom of the screen; the page scrolls above it. */
  .dock {
    position: sticky;
    bottom: 0;
    margin-top: auto;
    padding-block: var(--space-3) max(var(--space-3), env(safe-area-inset-bottom));
    background: linear-gradient(transparent, var(--color-bg) var(--space-4));
  }

  .model {
    margin: var(--space-2) 0 0;
    font-size: var(--text-xs);
    color: var(--color-text-muted);
    text-align: center;
  }
</style>
