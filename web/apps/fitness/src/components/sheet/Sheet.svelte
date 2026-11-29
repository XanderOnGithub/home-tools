<!--
  A modal sheet: slides up from the bottom on phones (within thumb
  reach), a centered dialog on wide screens. A native <dialog> with
  showModal(), so focus, Esc and hiding the page from screen readers come
  free. The content scrolls; the title row and its Close button stay put.
  Tapping the backdrop closes it too.
-->
<script lang="ts">
  import type { Snippet } from 'svelte'

  let {
    open = $bindable(false),
    title,
    children,
    footer,
  }: {
    open?: boolean
    title: string
    children: Snippet
    footer?: Snippet
  } = $props()

  const id = $props.id()
  let dialog: HTMLDialogElement

  $effect(() => {
    if (open && !dialog.open) dialog.showModal()
    else if (!open && dialog.open) dialog.close()
  })

  // A click on the <dialog> itself (not its content) is the backdrop.
  function backdrop(e: MouseEvent) {
    if (e.target === dialog) open = false
  }
</script>

<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_noninteractive_element_interactions (Esc closes it) -->
<dialog bind:this={dialog} class="dialog sheet" aria-labelledby="{id}-title" onclose={() => (open = false)} onclick={backdrop}>
  <header class="head">
    <h2 id="{id}-title">{title}</h2>
    <button type="button" class="btn btn-icon" aria-label="Close" onclick={() => (open = false)}>
      <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M6 6l12 12 M18 6L6 18" /></svg>
    </button>
  </header>
  <div class="body">
    {#if open}{@render children()}{/if}
  </div>
  {#if footer}<footer class="foot">{@render footer()}</footer>{/if}
</dialog>

<style>
  .sheet {
    width: min(36rem, calc(100vw - 2 * var(--space-3)));
    max-height: min(46rem, calc(100dvh - 2 * var(--space-6)));
  }

  /* Phones: pinned to the bottom edge, full width, rounded on top only. */
  @media (max-width: 40rem) {
    .sheet {
      width: 100%;
      max-width: none;
      max-height: 88dvh;
      margin: auto 0 0;
      border-width: 1px 0 0;
      border-radius: var(--radius-lg) var(--radius-lg) 0 0;
    }

    .sheet[open] {
      animation: rise var(--duration-normal) var(--ease-out);
    }
  }

  @keyframes rise {
    from {
      translate: 0 2rem;
      opacity: 0;
    }
  }

  .head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: var(--space-3);
    padding: var(--space-3) var(--space-2) var(--space-2) var(--space-5);
  }

  h2 {
    font-size: var(--text-lg);
    font-weight: var(--weight-bold);
  }

  .head svg {
    width: 1.25rem;
    height: 1.25rem;
    fill: none;
    stroke: currentColor;
    stroke-width: 2;
    stroke-linecap: round;
  }

  .body {
    flex: 1;
    overflow-y: auto;
    padding: var(--space-1) var(--space-5) var(--space-5);
  }

  .foot {
    padding: var(--space-3) var(--space-5) calc(var(--space-3) + env(safe-area-inset-bottom));
    border-top: 1px solid var(--color-border);
  }
</style>
