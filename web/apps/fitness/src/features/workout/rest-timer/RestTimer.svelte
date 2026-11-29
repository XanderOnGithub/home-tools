<!--
  Rest countdown between sets, as one compact bar at the bottom of
  workout mode: the time left, what's next, ±15 s and Skip. A thin accent
  bar along its top empties as the rest runs out, so the sets above stay
  on screen while you rest (and can be changed for the next set).

  Time is computed from a fixed end timestamp, not by counting ticks, so
  it stays right even if the phone sleeps or the tab is in the background.
  Screen readers get "Rest started"/"Rest over" from the parent's live
  region rather than a per-second announcement.
-->
<script lang="ts">
  let {
    endsAt,
    total,
    now,
    next = '',
    onadjust,
    onskip,
  }: {
    endsAt: number // epoch ms
    total: number // seconds the rest started with (for the bar)
    now: number // epoch ms, ticked by the parent
    next?: string // what comes after the rest ("Set 2 · 10 × 135 lb")
    onadjust: (deltaSec: number) => void
    onskip: () => void
  } = $props()

  let left = $derived(Math.max(0, Math.ceil((endsAt - now) / 1000)))
  let clock = $derived(`${Math.floor(left / 60)}:${String(left % 60).padStart(2, '0')}`)
  let progress = $derived(total > 0 ? Math.min(1, left / total) : 0)
</script>

<div class="rest" role="timer" aria-label="Rest timer, {clock} left">
  <span class="bar" aria-hidden="true"><span style:scale="{progress} 1"></span></span>
  <div class="time">
    <span class="label">Rest</span>
    <span class="clock" aria-hidden="true">{clock}</span>
    {#if next}<span class="next">Next: {next}</span>{/if}
  </div>
  <div class="controls">
    <button type="button" class="btn btn-secondary btn-sm" aria-label="15 seconds less" onclick={() => onadjust(-15)}>
      −15
    </button>
    <button type="button" class="btn btn-secondary btn-sm" aria-label="15 seconds more" onclick={() => onadjust(15)}>
      +15
    </button>
    <button type="button" class="btn btn-primary" onclick={onskip}>Skip</button>
  </div>
</div>

<style>
  .rest {
    position: relative;
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: var(--space-3);
  }

  /* Empties from right to left as the rest runs out. Sits on the
   * footer's top border (the footer pads by space-3 above us). */
  .bar {
    position: absolute;
    top: calc(-1 * var(--space-3) - 1px);
    right: calc(-1 * var(--space-4));
    left: calc(-1 * var(--space-4));
    height: 4px;
    background: var(--color-border);
  }

  .bar span {
    display: block;
    height: 100%;
    background: var(--color-accent);
    transform-origin: left;
    transition: scale 250ms linear;
  }

  .time {
    display: grid;
    grid-template-columns: auto 1fr;
    align-items: baseline;
    column-gap: var(--space-2);
    min-width: 0;
  }

  .label {
    color: var(--color-text-muted);
    font-size: var(--text-sm);
    font-weight: var(--weight-semibold);
  }

  .clock {
    font-size: var(--text-2xl);
    font-weight: var(--weight-extrabold);
    font-variant-numeric: tabular-nums;
    line-height: 1.1;
  }

  .next {
    grid-column: 1 / -1;
    overflow: hidden;
    color: var(--color-text-muted);
    font-size: var(--text-xs);
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .controls {
    display: flex;
    flex: none;
    align-items: center;
    gap: var(--space-2);
  }

  .controls .btn-sm {
    padding: 0 var(--space-2);
    min-width: 3rem;
    font-variant-numeric: tabular-nums;
  }

  @media (prefers-reduced-motion: reduce) {
    .bar span {
      transition: none;
    }
  }
</style>
