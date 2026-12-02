<!--
  A tool tag: the tool's mini mascot and name. In the composer it has a
  remove button; on a message it just says which tool the message was for,
  or which tool the chat used.
-->
<script lang="ts">
  import { ToolMascot } from '@home-tools/ui/tool-mascot'
  import { tagById } from '../tags'

  let { id, prefix = '@', onremove }: { id: string; prefix?: string; onremove?: () => void } = $props()

  let tag = $derived(tagById(id))
</script>

{#if tag}
  <span class="chip" data-accent={tag.tool.color}>
    <span class="mascot"><ToolMascot tool={tag.tool} /></span>
    <span>{prefix}{tag.tool.name}</span>
    {#if onremove}
      <button type="button" class="remove" onclick={onremove} aria-label="Remove {tag.tool.name} tag">
        <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M7 7l10 10 M17 7L7 17" /></svg>
      </button>
    {/if}
  </span>
{/if}

<style>
  .chip {
    display: inline-flex;
    align-items: center;
    gap: var(--space-1);
    padding: 0.125rem var(--space-2) 0.125rem 0.25rem;
    border-radius: 999px;
    background: color-mix(in oklab, var(--color-avatar) 22%, var(--color-surface));
    color: var(--color-text);
    font-size: var(--text-sm);
    font-weight: var(--weight-semibold);
    line-height: 1.5;
    white-space: nowrap;
  }

  .mascot {
    width: 1.25rem;
    /* the props (sparkles, the bubble) stick out; keep the chip's height */
    margin-block: -0.125rem;
  }

  .remove {
    display: grid;
    place-items: center;
    width: 1.5rem;
    height: 1.5rem;
    margin-right: calc(-1 * var(--space-1));
    padding: 0;
    border: none;
    border-radius: 50%;
    background: none;
    color: var(--color-text-muted);
    cursor: pointer;
  }

  .remove:hover {
    background: color-mix(in oklab, var(--color-text) 10%, transparent);
    color: var(--color-text);
  }

  .remove svg {
    width: 0.875rem;
    height: 0.875rem;
    fill: none;
    stroke: currentColor;
    stroke-width: 2.5;
    stroke-linecap: round;
  }
</style>
