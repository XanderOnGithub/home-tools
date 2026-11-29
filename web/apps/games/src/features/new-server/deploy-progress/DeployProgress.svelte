<!--
  The last step of New server: what Home Tools is doing, one line per
  step (done ✓, running spinner, failed ✕, "still starting" !), with the
  detail of the running or failed step under it. The list is a live
  region, so screen readers hear each step as it changes.
-->
<script lang="ts">
  import type { Job } from '@/features/new-server'

  let { job }: { job: Job } = $props()

  const ICON = {
    done: 'M5 12.5l4.5 4.5L19 7.5',
    failed: 'M7 7l10 10 M17 7 7 17',
    warning: 'M12 7v6 M12 16.5h.01',
  }
  const SAYS = { pending: 'Waiting', running: 'In progress', done: 'Done', failed: 'Failed', warning: 'Still going' }
</script>

<ol class="steps" aria-live="polite">
  {#each job.steps as step, i (i)}
    <li class="step {step.state}">
      <span class="mark" aria-hidden="true">
        {#if step.state === 'running'}
          <span class="spinner"></span>
        {:else if step.state === 'pending'}
          {i + 1}
        {:else}
          <svg viewBox="0 0 24 24"><path d={ICON[step.state]} /></svg>
        {/if}
      </span>
      <span class="text">
        <span class="label">{step.label}<span class="visually-hidden">: {SAYS[step.state]}</span></span>
        {#if step.detail && step.state !== 'pending'}<span class="detail">{step.detail}</span>{/if}
      </span>
    </li>
  {/each}
</ol>

<style>
  .steps {
    display: flex;
    flex-direction: column;
    margin: 0;
    padding: 0;
    list-style: none;
  }

  .step {
    position: relative;
    display: grid;
    grid-template-columns: 2rem 1fr;
    gap: var(--space-3);
    padding-bottom: var(--space-5);
  }

  /* The line joining the marks. */
  .step:not(:last-child)::before {
    content: '';
    position: absolute;
    top: 2rem;
    bottom: 0;
    left: calc(1rem - 1px);
    width: 2px;
    background: var(--color-border);
  }

  .step.done:not(:last-child)::before {
    background: var(--color-accent);
  }

  .mark {
    display: grid;
    place-items: center;
    width: 2rem;
    height: 2rem;
    border: 2px solid var(--color-border-strong);
    border-radius: 50%;
    background: var(--color-surface);
    color: var(--color-text-muted);
    font-size: var(--text-sm);
    font-weight: var(--weight-bold);
  }

  .done .mark {
    border-color: var(--color-accent);
    background: var(--color-accent);
    color: var(--color-on-accent);
  }

  .running .mark {
    border-color: var(--color-accent);
  }

  .failed .mark {
    border-color: var(--color-danger);
    background: var(--color-danger-subtle);
    color: var(--color-danger-text);
  }

  .warning .mark {
    border-color: var(--color-warning-text);
    color: var(--color-warning-text);
    background: var(--color-warning-subtle);
  }

  svg {
    width: 1.1rem;
    height: 1.1rem;
    fill: none;
    stroke: currentColor;
    stroke-width: 3;
    stroke-linecap: round;
    stroke-linejoin: round;
  }

  .spinner {
    width: 1rem;
    height: 1rem;
    border: 2px solid var(--color-accent-subtle);
    border-top-color: var(--color-accent);
    border-radius: 50%;
    animation: spin 0.8s linear infinite;
  }

  @keyframes spin {
    to {
      rotate: 360deg;
    }
  }

  .text {
    display: flex;
    flex-direction: column;
    gap: var(--space-1);
    padding-top: 0.3rem;
  }

  .label {
    font-weight: var(--weight-semibold);
  }

  .pending .label {
    color: var(--color-text-muted);
    font-weight: var(--weight-medium);
  }

  .detail {
    color: var(--color-text-muted);
    font-size: var(--text-sm);
  }

  .failed .detail {
    color: var(--color-danger-text);
  }

  @media (prefers-reduced-motion: reduce) {
    .spinner {
      animation-duration: 2.4s;
    }
  }
</style>
