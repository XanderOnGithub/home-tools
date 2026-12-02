<!--
  A change the chat wants to make, waiting for your OK (decision #74).
  Everything on it comes from the server's checked values, never from the
  model's words. Confirm runs it once; Cancel drops it. Afterwards the
  card stays as a record: Done, Didn't work, Cancelled or Expired.
-->
<script lang="ts">
  import { api, ApiError } from '@home-tools/ui/api'
  import { Badge } from '@home-tools/ui/components/badge'
  import { ToolMascot } from '@home-tools/ui/tool-mascot'
  import { tagById } from '../tags'
  import type { Action } from '../types'

  let { action, onchange }: { action: Action; onchange: (a: Action) => void } = $props()

  let busy = $state<'confirm' | 'cancel' | null>(null)

  async function act(kind: 'confirm' | 'cancel') {
    busy = kind
    if (kind === 'confirm') onchange({ ...action, state: 'running' })
    try {
      onchange(await api.post<Action>(`/api/actions/${action.id}/${kind}`, {}))
    } catch (e) {
      const gone = e instanceof ApiError && e.status === 410
      onchange({
        ...action,
        state: gone ? 'expired' : 'failed',
        result: e instanceof Error ? e.message : 'Something went wrong.',
      })
    } finally {
      busy = null
    }
  }

  const BADGES = {
    pending: { tone: 'accent', text: 'Needs your OK' },
    running: { tone: 'accent', text: 'Working' },
    done: { tone: 'success', text: 'Done' },
    failed: { tone: 'danger', text: "Didn't work" },
    cancelled: { tone: 'neutral', text: 'Cancelled' },
    expired: { tone: 'neutral', text: 'Expired' },
  } as const

  let badge = $derived(BADGES[action.state])
  let tag = $derived(tagById(action.area))
  let open = $derived(action.state === 'pending' || action.state === 'running')
</script>

<article class="action" class:open aria-label={action.title}>
  <header>
    <h3>
      {#if tag}<span class="mini" data-accent={tag.tool.color} title={tag.tool.name}><ToolMascot tool={tag.tool} /></span>{/if}
      {action.title}
    </h3>
    <Badge tone={badge.tone} dot={open} pulse={action.state === 'running'}>{badge.text}</Badge>
  </header>

  <dl>
    {#each action.details as d (d.label)}
      <div class="row" class:long={d.value.length > 40}>
        <dt>{d.label}</dt>
        <dd>{d.value}</dd>
      </div>
    {/each}
  </dl>

  {#if action.warning && open}
    <p class="warning">
      <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M12 3.5 2.5 20h19L12 3.5z M12 10v4 M12 17h.01" /></svg>
      {action.warning}
    </p>
  {/if}

  {#if open}
    <div class="buttons">
      <button type="button" class="btn btn-secondary" disabled={busy !== null} onclick={() => act('cancel')}>Cancel</button>
      <button
        type="button"
        class="btn {action.warning ? 'btn-danger' : 'btn-primary'}"
        disabled={busy !== null}
        aria-busy={action.state === 'running'}
        onclick={() => act('confirm')}
      >
        {action.state === 'running' ? `${action.verb}…` : 'Confirm'}
      </button>
    </div>
  {:else if action.result}
    <p class="result" class:failed={action.state === 'failed' || action.state === 'expired'} role="status">{action.result}</p>
  {/if}
</article>

<style>
  .action {
    display: flex;
    flex-direction: column;
    gap: var(--space-3);
    padding: var(--space-4);
    border: 1px solid var(--color-border);
    border-radius: var(--radius-lg);
    background: var(--color-surface);
    box-shadow: var(--edge-card);
  }

  .action.open {
    border-color: color-mix(in oklab, var(--color-accent) 45%, var(--color-border));
  }

  header {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: var(--space-2);
  }

  h3 {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    margin: 0;
    font-size: var(--text-md);
    font-weight: var(--weight-bold);
  }

  .mini {
    flex: none;
    width: 1.75rem;
  }

  dl {
    display: flex;
    flex-direction: column;
    gap: var(--space-1);
    margin: 0;
    font-size: var(--text-sm);
  }

  .row {
    display: grid;
    grid-template-columns: 8rem 1fr;
    gap: var(--space-3);
  }

  .row.long {
    grid-template-columns: 1fr;
    gap: var(--space-1);
  }

  .row.long dd {
    padding: var(--space-2) var(--space-3);
    border-radius: var(--radius-md);
    background: var(--color-surface-sunken);
    white-space: pre-wrap;
  }

  dt {
    color: var(--color-text-muted);
  }

  dd {
    margin: 0;
    font-weight: var(--weight-medium);
    overflow-wrap: anywhere;
  }

  .warning {
    display: flex;
    gap: var(--space-2);
    align-items: flex-start;
    margin: 0;
    font-size: var(--text-sm);
    color: var(--color-danger-text);
  }

  .warning svg {
    flex: none;
    width: 1.125rem;
    height: 1.125rem;
    fill: none;
    stroke: currentColor;
    stroke-width: 2;
    stroke-linecap: round;
    stroke-linejoin: round;
  }

  .buttons {
    display: flex;
    justify-content: flex-end;
    gap: var(--space-2);
  }

  .result {
    margin: 0;
    font-size: var(--text-sm);
    color: var(--color-text-muted);
  }

  .result.failed {
    color: var(--color-danger-text);
  }

  @media (max-width: 30rem) {
    .buttons .btn {
      flex: 1;
    }
  }
</style>
