<!--
  Where you type. Enter sends, Shift+Enter adds a line; the box grows
  with the text. While the chat answers, Send becomes Stop.
-->
<script lang="ts">
  let {
    busy,
    onsend,
    onstop,
    input = $bindable(),
  }: { busy: boolean; onsend: (text: string) => void; onstop: () => void; input?: HTMLTextAreaElement } = $props()

  let text = $state('')

  function send(e?: Event) {
    e?.preventDefault()
    const t = text.trim()
    if (!t || busy) return
    onsend(t)
    text = ''
  }

  function onkeydown(e: KeyboardEvent) {
    if (e.key === 'Enter' && !e.shiftKey && !e.isComposing) send(e)
  }
</script>

<form class="composer" onsubmit={send}>
  <label class="visually-hidden" for="chat-input">Message</label>
  <textarea
    id="chat-input"
    bind:this={input}
    bind:value={text}
    {onkeydown}
    rows="1"
    maxlength="4000"
    placeholder="Message Chat"
    autocomplete="off"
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
</form>

<style>
  .composer {
    display: flex;
    align-items: flex-end;
    gap: var(--space-2);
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
