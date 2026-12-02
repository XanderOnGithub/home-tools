<!--
  Where you type. Enter sends, Shift+Enter adds a line; the box grows
  with the text. While the chat answers, Send becomes Stop.

  Typing @ opens the tool tags (@games, @discord, @fitness), filtered as
  you type; Enter, Tab or a tap picks one and it becomes a chip with the
  tool's mascot. Tags go with the next message and narrow the chat to
  those tools. Backspace in an empty box removes the last tag.
-->
<script lang="ts">
  import { ToolMascot } from '@home-tools/ui/tool-mascot'
  import { TagChip } from '../tag-chip'
  import { matchTags, type Tag } from '../tags'

  let {
    busy,
    onsend,
    onstop,
    input = $bindable(),
  }: {
    busy: boolean
    onsend: (text: string, tags: string[]) => void
    onstop: () => void
    input?: HTMLTextAreaElement
  } = $props()

  let text = $state('')
  let tags = $state<string[]>([])
  let caret = $state(0)
  let active = $state(0)
  let dismissed = $state(false) // Escape closed the menu for this @word

  // The "@word" being typed right before the caret, if any.
  let typing = $derived(/(^|\s)@(\w*)$/.exec(text.slice(0, caret)))
  let options = $derived(typing && !dismissed ? matchTags(typing[2]).filter((t) => !tags.includes(t.id)) : [])
  let open = $derived(options.length > 0)

  $effect(() => {
    void typing?.[2] // a new @word: start from the top, menu allowed again
    active = 0
    dismissed = false
  })

  function pick(tag: Tag) {
    if (!typing) return
    const start = caret - typing[2].length - 1
    text = (text.slice(0, start) + text.slice(caret)).replace(/^\s+/, '')
    tags.push(tag.id)
    caret = start
    queueMicrotask(() => {
      input?.focus()
      input?.setSelectionRange(start, start)
    })
  }

  function send(e?: Event) {
    e?.preventDefault()
    const t = text.trim()
    if (!t || busy) return
    onsend(t, [...tags])
    text = ''
    tags = []
  }

  function onkeydown(e: KeyboardEvent) {
    if (open) {
      if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
        e.preventDefault()
        active = (active + (e.key === 'ArrowDown' ? 1 : options.length - 1)) % options.length
        return
      }
      if ((e.key === 'Enter' || e.key === 'Tab') && !e.isComposing) {
        e.preventDefault()
        pick(options[active])
        return
      }
      if (e.key === 'Escape') {
        dismissed = true
        return
      }
    }
    if (e.key === 'Backspace' && text === '' && tags.length > 0) tags.pop()
    if (e.key === 'Enter' && !e.shiftKey && !e.isComposing) send(e)
  }

  const track = () => (caret = input?.selectionStart ?? text.length)
</script>

<form class="composer" onsubmit={send}>
  {#if open}
    <ul class="menu tag-menu" id="tag-menu" role="listbox" aria-label="Tools">
      {#each options as tag, i (tag.id)}
        <li
          id="tag-{tag.id}"
          class="menu-item"
          role="option"
          aria-selected={i === active}
          data-accent={tag.tool.color}
          onpointerdown={(e) => {
            e.preventDefault() // keep focus in the box
            pick(tag)
          }}
          onpointerenter={() => (active = i)}
        >
          <span class="mascot"><ToolMascot tool={tag.tool} /></span>
          <span class="label">
            <strong>@{tag.tool.name}</strong>
            <small>{tag.tool.description}</small>
          </span>
        </li>
      {/each}
    </ul>
  {/if}

  {#if tags.length > 0}
    <div class="tags" aria-label="Tools for this message">
      {#each tags as id, i (id)}
        <TagChip {id} onremove={() => tags.splice(i, 1)} />
      {/each}
    </div>
  {/if}

  <div class="row">
    <label class="visually-hidden" for="chat-input">Message</label>
    <textarea
      id="chat-input"
      bind:this={input}
      bind:value={text}
      {onkeydown}
      oninput={track}
      onkeyup={track}
      onclick={track}
      rows="1"
      maxlength="4000"
      placeholder={tags.length ? 'Ask about it' : 'Message Chat · @ for a tool'}
      autocomplete="off"
      role="combobox"
      aria-expanded={open}
      aria-controls="tag-menu"
      aria-autocomplete="list"
      aria-activedescendant={open ? `tag-${options[active]?.id}` : undefined}
    ></textarea>
    {#if busy}
      <button type="button" class="btn btn-secondary btn-icon-only" onclick={onstop} aria-label="Stop">
        <svg viewBox="0 0 24 24" aria-hidden="true"><rect x="7" y="7" width="10" height="10" rx="1.5" /></svg>
      </button>
    {:else}
      <button type="submit" class="btn btn-primary btn-icon-only" disabled={!text.trim()} aria-label="Send">
        <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M12 19V5 M6 11l6-6 6 6" /></svg>
      </button>
    {/if}
  </div>
</form>

<style>
  .composer {
    position: relative;
    display: flex;
    flex-direction: column;
    gap: var(--space-1);
    padding: var(--space-2);
    border: 1px solid var(--color-border-strong);
    border-radius: var(--radius-lg);
    background: var(--color-surface);
    box-shadow: var(--shadow-md);
  }

  .composer:focus-within {
    border-color: var(--color-accent);
    outline: 2px solid color-mix(in oklab, var(--color-accent) 30%, transparent);
  }

  .row {
    display: flex;
    align-items: flex-end;
    gap: var(--space-2);
  }

  .tags {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-1);
    padding: var(--space-1) var(--space-1) 0;
  }

  /* The shared .menu look, opened above the box (the keyboard is below). */
  .tag-menu {
    position: absolute;
    bottom: calc(100% + var(--space-2));
    left: 0;
    min-width: min(20rem, 100%);
    z-index: 10;
    margin: 0;
    padding: var(--space-1);
    list-style: none;
    opacity: 1; /* .menu starts hidden for popovers; this one is just shown */
    translate: none;
  }

  .tag-menu .menu-item {
    display: flex;
    align-items: center;
    gap: var(--space-3);
    cursor: pointer;
  }

  .tag-menu .menu-item[aria-selected='true'] {
    background: var(--color-surface-sunken);
  }

  .tag-menu .mascot {
    flex: none;
    width: 2rem;
  }

  .label {
    display: flex;
    flex-direction: column;
    line-height: 1.3;
  }

  .label small {
    color: var(--color-text-muted);
    font-size: var(--text-sm);
  }

  textarea {
    flex: 1;
    min-height: 2.75rem;
    max-height: 12rem;
    padding: var(--space-2) var(--space-2);
    border: none;
    background: none;
    resize: none;
    field-sizing: content;
    font-size: var(--text-md);
    outline: none;
    box-shadow: none;
  }

  .btn-icon-only {
    flex: none;
    width: 2.75rem;
    min-width: 2.75rem;
    height: 2.75rem;
    padding: 0;
  }

  svg {
    width: 1.25rem;
    height: 1.25rem;
    fill: none;
    stroke: currentColor;
    stroke-width: 2.25;
    stroke-linecap: round;
    stroke-linejoin: round;
  }

  rect {
    fill: currentColor;
    stroke: none;
  }
</style>
