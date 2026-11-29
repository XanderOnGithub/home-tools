<!--
  A big number with − and + on either side: reps and weight in workout
  mode, where a sweaty thumb hits a button more reliably than a number pad.
  The number itself is still a text box, so any value can be typed.

  The value stays text (like every input in workout mode), so a typed
  "187.5" or an empty bodyweight box survives untouched; the buttons parse
  it and step to the next multiple of `step`. Below `min` (or at 0 when `empty`
  is allowed) the box empties instead of showing 0.
-->
<script lang="ts">
  import { parseNumber } from '@home-tools/ui/units'

  let {
    value = $bindable(''),
    step = 1,
    unit,
    label,
    inputmode = 'numeric',
    maxlength = 3,
    placeholder = '',
    allowEmpty = false,
    oninput,
  }: {
    value?: string
    step?: number
    unit: string // shown under the number ("reps", "lb")
    label: string // full name for screen readers ("Weight, set 2")
    inputmode?: 'numeric' | 'decimal'
    maxlength?: number
    placeholder?: string
    allowEmpty?: boolean // 0 → empty (bodyweight: no added weight)
    oninput?: () => void
  } = $props()

  const id = $props.id()

  let n = $derived(value.trim() === '' ? 0 : parseNumber(value))
  let canLower = $derived(Number.isFinite(n) && n > 0)

  function change(delta: number) {
    const base = Number.isFinite(n) ? n : 0
    // Snap to the step: 110.2 lb (a converted 50 kg) → 115 or 110.
    const k = base / step
    const snapped = delta > 0 ? Math.floor(k + 1e-9) + 1 : Math.ceil(k - 1e-9) - 1
    const next = Math.round(snapped * step * 10) / 10
    if (next <= 0) value = allowEmpty || delta < 0 ? '' : String(step)
    else value = String(next)
    oninput?.()
  }
</script>

<div class="wrap"><div class="stepper">
  <button type="button" class="step" aria-label="Less, {label}" disabled={!canLower} onclick={() => change(-step)}>
    <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M6 12h12" /></svg>
  </button>
  <label class="value" for={id}>
    <input
      {id}
      type="text"
      {inputmode}
      {maxlength}
      {placeholder}
      autocomplete="off"
      bind:value
      {oninput}
      aria-label={label}
    />
    <span class="unit" aria-hidden="true">{unit}</span>
  </label>
  <button type="button" class="step" aria-label="More, {label}" onclick={() => change(step)}>
    <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M6 12h12 M12 6v12" /></svg>
  </button>
</div></div>

<style>
  /* Wide (a phone's full card width): "9 reps" on one line; narrow (two
   * side by side): the unit under the number. */
  .wrap {
    container-type: inline-size;
  }

  .stepper {
    display: grid;
    grid-template-columns: var(--touch-target) minmax(0, 1fr) var(--touch-target);
    align-items: center;
    gap: var(--space-1);
  }

  .value {
    display: flex;
    flex-direction: column;
    align-items: center;
    min-width: 0;
  }

  /* The number is the hero: no box until it's touched. */
  .value input {
    width: 100%;
    min-width: 0;
    min-height: 3.25rem;
    padding: 0;
    border-color: transparent;
    background: none;
    font-size: var(--text-3xl);
    font-weight: var(--weight-extrabold);
    font-variant-numeric: tabular-nums;
    line-height: 1;
    text-align: center;
  }

  .value input:hover,
  .value input:focus {
    border-color: var(--color-border-strong);
    background: var(--color-bg);
  }

  .value input::placeholder {
    color: var(--color-text-muted);
    font-size: var(--text-2xl);
  }

  @container (min-width: 16rem) {
    .value {
      flex-direction: row;
      align-items: baseline;
      justify-content: center;
      gap: var(--space-2);
    }

    .value input {
      width: 3em;
    }

    /* Sized to the number, so "9 reps" sits centered as one group. */
    @supports (field-sizing: content) {
      .value input {
        width: auto;
        min-width: 1.5ch;
        padding: 0 var(--space-1);
        field-sizing: content;
      }
    }
  }

  .unit {
    color: var(--color-text-muted);
    font-size: var(--text-sm);
    font-weight: var(--weight-semibold);
  }

  .step {
    display: grid;
    place-items: center;
    width: var(--touch-target);
    height: var(--touch-target);
    padding: 0;
    border: 1px solid var(--color-border);
    border-radius: var(--radius-full);
    background: var(--color-surface);
    box-shadow: 0 2px 0 var(--color-border);
    color: var(--color-text);
    cursor: pointer;
    transition:
      translate var(--duration-fast) var(--ease-out),
      box-shadow var(--duration-fast) var(--ease-out),
      background var(--duration-fast) var(--ease-out);
  }

  .step:active:not(:disabled) {
    translate: 0 2px;
    box-shadow: 0 0 0 var(--color-border);
    background: var(--color-accent-subtle);
  }

  .step:disabled {
    cursor: not-allowed;
    opacity: 0.4;
  }

  @media (hover: hover) and (pointer: fine) {
    .step:hover:not(:disabled) {
      background: var(--color-surface-sunken);
    }
  }

  .step svg {
    width: 1.25rem;
    height: 1.25rem;
    fill: none;
    stroke: currentColor;
    stroke-width: 2.5;
    stroke-linecap: round;
  }
</style>
