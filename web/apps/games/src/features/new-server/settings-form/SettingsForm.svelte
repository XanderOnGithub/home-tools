<!--
  Step 2 of New server: the game's settings, drawn from the fields its
  adapter describes (decision #65), so a new game needs no new form. The
  everyday ones come first; ports, memory and the rest sit under
  "Advanced", closed, with defaults that work. Inputs by kind: text,
  password, number (with its unit), a switch for on/off, and a select;
  a select whose choices explain themselves (Minecraft's server
  software) becomes a row of option cards instead. The server checks
  everything again; this only keeps values in shape while typing.
-->
<script lang="ts">
  import { Field as FieldBox } from '@home-tools/ui/components/field'
  import { ToggleSwitch } from '@home-tools/ui/components/toggle-switch'
  import type { CatalogGame, Field } from '@/features/new-server'

  let {
    game,
    values = $bindable(),
    storage,
  }: { game: CatalogGame; values: Record<string, string>; storage?: string } = $props()

  let basic = $derived(game.fields.filter((f) => !f.advanced))
  let advanced = $derived(game.fields.filter((f) => f.advanced))
  let cards = (f: Field) => f.kind === 'select' && (f.options ?? []).every((o) => o.help)

  function hint(f: Field): string | undefined {
    if (f.kind === 'number' && f.max) return [f.help, `${f.min ?? 0}–${f.max}${f.unit ? ' ' + f.unit : ''}`].filter(Boolean).join(' ')
    return f.help
  }
</script>

{#snippet field(f: Field)}
  {#if cards(f)}
    <fieldset class="wide">
      <legend>{f.label}</legend>
      <div class="options">
        {#each f.options ?? [] as o (o.value)}
          <label class="option">
            <input type="radio" name={f.key} value={o.value} bind:group={values[f.key]} />
            <span class="option-label">{o.label}</span>
            <span class="option-hint">{o.help}</span>
          </label>
        {/each}
      </div>
    </fieldset>
  {:else if f.kind === 'toggle'}
    <div class="toggle wide">
      <div class="toggle-text">
        <span class="toggle-label" id="label-{f.key}">{f.label}</span>
        {#if f.help}<span class="toggle-hint">{f.help}</span>{/if}
      </div>
      <ToggleSwitch
        label={f.label}
        checked={values[f.key] === 'true'}
        onchange={(on) => (values[f.key] = String(on))}
      />
    </div>
  {:else}
    <FieldBox label={f.label} hint={hint(f)} optional={!f.required && !f.default && (f.kind === 'text' || f.kind === 'password')}>
      {#snippet children(attrs)}
        {#if f.kind === 'select'}
          <select {...attrs} bind:value={values[f.key]}>
            {#each f.options ?? [] as o (o.value)}<option value={o.value}>{o.label}</option>{/each}
          </select>
        {:else if f.kind === 'number'}
          <div class="number">
            <input
              {...attrs}
              type="text"
              inputmode="numeric"
              pattern="[0-9]*"
              autocomplete="off"
              bind:value={values[f.key]}
            />
            {#if f.unit}<span class="unit">{f.unit}</span>{/if}
          </div>
        {:else}
          <input
            {...attrs}
            type={f.kind === 'password' ? 'password' : 'text'}
            autocomplete={f.kind === 'password' ? 'new-password' : 'off'}
            maxlength={f.max || undefined}
            required={f.required}
            bind:value={values[f.key]}
          />
        {/if}
      {/snippet}
    </FieldBox>
  {/if}
{/snippet}

<div class="form">
  <div class="fields">
    {#each basic as f (f.key)}{@render field(f)}{/each}
  </div>

  {#if advanced.length}
    <details class="advanced">
      <summary>
        <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M9 6l6 6-6 6" /></svg>
        Advanced
        <span class="summary-hint">Ports, memory and more. The defaults work.</span>
      </summary>
      <div class="fields">
        {#each advanced as f (f.key)}{@render field(f)}{/each}
        {#if storage}
          <p class="storage wide">Files are kept in <code>{storage}/&lt;server&gt;</code> on the server.</p>
        {/if}
      </div>
    </details>
  {/if}
</div>

<style>
  .form {
    display: flex;
    flex-direction: column;
    gap: var(--space-6);
  }

  .fields {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(min(15rem, 100%), 1fr));
    gap: var(--space-5) var(--space-4);
    align-items: start;
  }

  .wide {
    grid-column: 1 / -1;
  }

  fieldset {
    margin: 0;
    padding: 0;
    border: none;
    min-width: 0;
  }

  legend {
    margin-bottom: var(--space-2);
    font-size: var(--text-sm);
    font-weight: var(--weight-medium);
  }

  .options {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(min(12rem, 100%), 1fr));
    gap: var(--space-2);
  }

  /* The whole card is the radio's label (like the routine builder). */
  .option {
    display: grid;
    grid-template-columns: auto 1fr;
    align-content: start;
    align-items: center;
    gap: 0 var(--space-2);
    min-height: var(--touch-target);
    padding: var(--space-3);
    border: 1px solid var(--color-border-strong);
    border-radius: var(--radius-md);
    background: var(--color-surface);
    cursor: pointer;
    transition:
      background-color var(--duration-fast) var(--ease-out),
      border-color var(--duration-fast) var(--ease-out);
  }

  .option:has(input:checked) {
    border-color: var(--color-accent);
    background: var(--color-accent-subtle);
  }

  .option:has(input:focus-visible) {
    outline: 2px solid var(--color-accent);
    outline-offset: 2px;
  }

  .option input {
    width: 1.1rem;
    height: 1.1rem;
    margin: 0;
    accent-color: var(--color-accent);
  }

  .option-label {
    font-weight: var(--weight-semibold);
  }

  .option-hint {
    grid-column: 2;
    color: var(--color-text-muted);
    font-size: var(--text-sm);
  }

  @media (hover: hover) {
    .option:hover {
      border-color: var(--color-accent);
    }
  }

  .toggle {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: var(--space-4);
    padding: var(--space-3) 0;
    border-top: 1px solid var(--color-border);
  }

  .toggle-text {
    display: flex;
    flex-direction: column;
    gap: var(--space-1);
  }

  .toggle-label {
    font-size: var(--text-sm);
    font-weight: var(--weight-medium);
  }

  .toggle-hint,
  .storage,
  .summary-hint {
    color: var(--color-text-muted);
    font-size: var(--text-sm);
  }

  .number {
    display: flex;
    align-items: center;
    gap: var(--space-2);
  }

  .number input {
    flex: 1;
    min-width: 0;
  }

  .unit {
    color: var(--color-text-muted);
    font-size: var(--text-sm);
  }

  .advanced {
    border-top: 1px solid var(--color-border);
    padding-top: var(--space-4);
  }

  summary {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--space-1) var(--space-2);
    min-height: var(--touch-target);
    font-weight: var(--weight-semibold);
    cursor: pointer;
    list-style: none;
  }

  summary::-webkit-details-marker {
    display: none;
  }

  summary svg {
    width: 1.1rem;
    height: 1.1rem;
    fill: none;
    stroke: currentColor;
    stroke-width: 2;
    stroke-linecap: round;
    stroke-linejoin: round;
    transition: rotate var(--duration-fast) var(--ease-out);
  }

  .advanced[open] summary svg {
    rotate: 90deg;
  }

  .advanced[open] summary {
    margin-bottom: var(--space-4);
  }

  .summary-hint {
    font-weight: var(--weight-normal);
  }

  .storage {
    margin: 0;
  }

  @media (prefers-reduced-motion: reduce) {
    summary svg {
      transition: none;
    }
  }
</style>
