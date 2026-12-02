<!--
  One message. Yours sit on the right with your profile's blob at the
  bottom corner; the chat's sit on the left with its mascot, like two
  people texting. The chat's message also holds what it's looking up
  while it works, and any cards waiting for your OK.
-->
<script lang="ts">
  import { ProfileAvatar } from '@home-tools/ui/profiles/profile-avatar'
  import type { Profile } from '@home-tools/ui/profiles/types'
  import { ToolMascot } from '@home-tools/ui/tool-mascot'
  import { toolById } from '@home-tools/ui/tools'
  import { ActionCard } from '../action-card'
  import { TagChip } from '../tag-chip'
  import { tagById } from '../tags'
  import type { Action, ChatMessage } from '../types'

  let {
    message,
    profile,
    onaction,
  }: { message: ChatMessage; profile: Profile; onaction: (a: Action) => void } = $props()

  const chat = toolById('chat')!
  let mine = $derived(message.role === 'user')
  // With the voice on, the words appear as they're "said".
  let text = $derived(message.shown === undefined ? message.content : message.content.slice(0, message.shown))
  // Tools it used, except those a card below already shows the mascot of.
  let used = $derived((message.used ?? []).filter((a) => !message.actions.some((x) => x.area === a)))
  let thinking = $derived(message.streaming && !text && message.actions.length === 0)
</script>

<li class="message" class:mine>
  <span class="blob" data-accent={mine ? profile.color : chat.color} aria-hidden="true">
    {#if mine}<ProfileAvatar name={profile.name} />{:else}<ToolMascot tool={chat} />{/if}
  </span>
  <div class="stack">
    <span class="visually-hidden">{mine ? 'You' : 'Chat'}:</span>
    {#if mine && message.tags?.length}
      <div class="tags">
        {#each message.tags as id (id)}<TagChip {id} />{/each}
      </div>
    {/if}
    {#if text || thinking}
      <div class="bubble">
        {#if text}
          <p>{text}</p>
        {:else}
          <span class="dots" aria-label="Thinking"><i></i><i></i><i></i></span>
        {/if}
      </div>
    {/if}
    {#if message.streaming && message.status}
      {@const tag = message.statusArea ? tagById(message.statusArea) : undefined}
      <p class="status" role="status">
        {#if tag}<span class="mini" data-accent={tag.tool.color}><ToolMascot tool={tag.tool} bob /></span>{/if}
        {message.status}…
      </p>
    {/if}
    {#each message.actions as action (action.id)}
      <ActionCard {action} onchange={onaction} />
    {/each}
    {#if !mine && !message.streaming && used.length}
      <div class="tags used" aria-label="Tools it used">
        {#each used as id (id)}<TagChip {id} prefix="Used " />{/each}
      </div>
    {/if}
    {#if message.error}
      <p class="error" role="alert">{message.error}</p>
    {/if}
  </div>
</li>

<style>
  .message {
    display: flex;
    align-items: flex-end;
    gap: var(--space-2);
    max-width: 100%;
  }

  .message.mine {
    flex-direction: row-reverse;
  }

  /* The blob sits at the bubble's bottom corner, a little tucked in. */
  .blob {
    flex: none;
    width: 2.25rem;
    margin-bottom: calc(-1 * var(--space-1));
  }

  .message:not(.mine) .blob {
    /* room for the mascot's sparkles above its head */
    padding-top: var(--space-3);
  }

  .stack {
    display: flex;
    flex-direction: column;
    gap: var(--space-2);
    min-width: 0;
    max-width: min(36rem, 100% - 3rem);
  }

  .mine .stack {
    align-items: flex-end;
  }

  .bubble {
    padding: var(--space-2) var(--space-3);
    border: 1px solid var(--color-border);
    border-radius: var(--radius-lg) var(--radius-lg) var(--radius-lg) var(--radius-sm);
    background: var(--color-surface);
    box-shadow: var(--edge-card);
  }

  .mine .bubble {
    border-color: transparent;
    border-radius: var(--radius-lg) var(--radius-lg) var(--radius-sm) var(--radius-lg);
    background: var(--color-accent-subtle);
    box-shadow: 0 var(--depth-card) 0 color-mix(in oklab, var(--color-accent) 25%, transparent);
  }

  .bubble p {
    margin: 0;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }

  .tags {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-1);
  }

  .used {
    opacity: 0.85;
  }

  .status {
    display: flex;
    align-items: center;
    gap: var(--space-2);
  }

  .mini {
    width: 1.5rem;
  }

  .status,
  .error {
    margin: 0;
    font-size: var(--text-sm);
    color: var(--color-text-muted);
  }

  .error {
    color: var(--color-danger-text);
  }

  .dots {
    display: inline-flex;
    gap: 0.3rem;
    padding-block: 0.4rem;
  }

  .dots i {
    width: 0.45rem;
    height: 0.45rem;
    border-radius: 50%;
    background: var(--color-text-muted);
    animation: dot 1.2s ease-in-out infinite;
  }

  .dots i:nth-child(2) {
    animation-delay: 0.15s;
  }

  .dots i:nth-child(3) {
    animation-delay: 0.3s;
  }

  @keyframes dot {
    0%,
    60%,
    100% {
      opacity: 0.35;
      transform: none;
    }
    30% {
      opacity: 1;
      transform: translateY(-3px);
    }
  }

  @media (prefers-reduced-motion: reduce) {
    .dots i {
      animation: none;
    }
  }
</style>
