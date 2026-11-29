<!--
  server.properties as a form (decision #70): the settings people change,
  grouped (Players, Gameplay, World, Advanced) with switches, numbers and
  choices, then every other key as text under "All other settings".
  Settings Home Tools relies on (RCON, ports, the world folder) are shown
  but locked. Edits collect into one "Save" (a bar at the bottom says how
  many); saving backs the file up and applies on the next restart.
-->
<script lang="ts">
  import { onMount } from 'svelte'
  import { Card } from '@home-tools/ui/components/card'
  import { EmptyState } from '@home-tools/ui/components/empty-state'
  import { Skeleton, SkeletonGroup } from '@home-tools/ui/components/skeleton'
  import { ToggleSwitch } from '@home-tools/ui/components/toggle-switch'
  import { ApiError } from '@home-tools/ui/api'
  import { toast } from '@home-tools/ui/toast'
  import type { Server } from '@/features/servers'
  import { getProperties, saveProperties, type PropField, type Properties } from '@/features/addons'
  import { RestartBanner } from '@/features/addons/restart-banner'

  let { server }: { server: Server } = $props()

  let settings = $state<Properties | null>(null)
  let error = $state<string | null>(null)
  let edits = $state<Record<string, string>>({})
  let saving = $state(false)
  let saved = $state(false)
  let showOther = $state(false)

  const GROUPS = ['Players', 'Gameplay', 'World', 'Advanced']

  let count = $derived(Object.keys(edits).length)
  let locked = $derived(!settings?.writable)

  async function load() {
    try {
      settings = await getProperties(server.id)
      error = null
    } catch (err) {
      error = err instanceof ApiError ? err.message : 'The server didn’t answer.'
    }
  }

  onMount(load)

  function value(f: PropField) {
    return f.key in edits ? edits[f.key] : f.value
  }

  function set(f: PropField, v: string) {
    if (v === f.value) {
      const { [f.key]: _, ...rest } = edits
      edits = rest
    } else {
      edits = { ...edits, [f.key]: v }
    }
  }

  async function save() {
    saving = true
    try {
      await saveProperties(server.id, edits)
      toast(`Saved ${count} ${count === 1 ? 'setting' : 'settings'}`)
      edits = {}
      saved = true
      await load()
    } catch (err) {
      toast.error((err as Error).message)
    } finally {
      saving = false
    }
  }
</script>

{#if error && !settings}
  <EmptyState title="Can't show the settings" description={error}>
    {#snippet action()}<button type="button" class="btn btn-secondary" onclick={load}>Try again</button>{/snippet}
  </EmptyState>
{:else if !settings}
  <SkeletonGroup label="the settings">
    <Skeleton height="14rem" radius="lg" />
    <Skeleton height="14rem" radius="lg" />
  </SkeletonGroup>
{:else}
  {#if saved && server.state?.running}<RestartBanner {server} />{/if}
  {#if !settings.writable}<p class="notice">{settings.writable_hint}</p>{/if}

  <div class="groups">
    {#each GROUPS as g (g)}
      {@const fields = settings.fields.filter((f) => f.group === g)}
      {#if fields.length}
        <Card>
          <section aria-labelledby="group-{g}">
            <h2 id="group-{g}">{g}</h2>
            <ul>
              {#each fields as f (f.key)}
                {@render field(f)}
              {/each}
            </ul>
          </section>
        </Card>
      {/if}
    {/each}

    {#if settings.other.length}
      <Card>
        <section aria-labelledby="group-other">
          <button type="button" class="disclosure" aria-expanded={showOther} onclick={() => (showOther = !showOther)}>
            <h2 id="group-other">All other settings <span class="count">{settings.other.length}</span></h2>
            <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M6 9l6 6 6-6" /></svg>
          </button>
          {#if showOther}
            <p class="hint">As written in server.properties. Locked ones are what Home Tools uses to reach the server.</p>
            <ul>
              {#each settings.other as f (f.key)}
                {@render field(f)}
              {/each}
            </ul>
          {/if}
        </section>
      </Card>
    {/if}
  </div>

  {#if count > 0}
    <div class="savebar" role="region" aria-label="Unsaved changes">
      <span>{count} {count === 1 ? 'change' : 'changes'} · applies on the next restart</span>
      <div class="actions">
        <button type="button" class="btn btn-quiet" disabled={saving} onclick={() => (edits = {})}>Discard</button>
        <button type="button" class="btn btn-primary" disabled={saving} aria-busy={saving} onclick={save}>{saving ? 'Saving…' : 'Save'}</button>
      </div>
    </div>
  {/if}
{/if}

{#snippet field(f: PropField)}
  {@const id = `prop-${f.key.replace(/[^a-z0-9-]/gi, '-')}`}
  <li class="field" class:edited={f.key in edits} class:wide={f.kind === 'text'}>
    <div class="label">
      <label for={id}>{f.label}</label>
      {#if f.locked}<span class="lock">Locked</span>{/if}
      {#if f.help}<p class="hint">{f.help}</p>{/if}
    </div>
    {#if f.kind === 'bool'}
      <ToggleSwitch checked={value(f) === 'true'} label={f.label} busy={locked || !!f.locked || saving} onchange={(on) => set(f, String(on))} />
    {:else if f.kind === 'select'}
      <select {id} value={value(f)} disabled={locked || f.locked} onchange={(e) => set(f, e.currentTarget.value)}>
        {#each f.options ?? [] as o (o)}<option value={o}>{o[0].toUpperCase() + o.slice(1)}</option>{/each}
      </select>
    {:else if f.kind === 'int'}
      <input
        {id}
        type="number"
        inputmode="numeric"
        min={f.min}
        max={f.max}
        value={value(f)}
        disabled={locked || f.locked}
        onchange={(e) => set(f, e.currentTarget.value)}
      />
    {:else}
      <input {id} type="text" value={value(f)} disabled={locked || f.locked} maxlength="1000" autocomplete="off" oninput={(e) => set(f, e.currentTarget.value)} />
    {/if}
  </li>
{/snippet}

<style>
  .notice {
    margin: 0 0 var(--space-4);
    padding: var(--space-3) var(--space-4);
    border-radius: var(--radius-lg);
    background: var(--color-warning-subtle);
    font-size: var(--text-sm);
  }

  .groups {
    display: grid;
    gap: var(--space-4);
    align-items: start;
    padding-bottom: 5rem; /* room above the save bar */
  }

  @media (min-width: 56rem) {
    .groups {
      grid-template-columns: 1fr 1fr;
    }
  }

  section {
    display: flex;
    flex-direction: column;
    gap: var(--space-2);
  }

  h2 {
    font-size: var(--text-md);
  }

  .count {
    margin-left: var(--space-1);
    color: var(--color-text-muted);
    font-weight: var(--weight-medium);
  }

  ul {
    display: flex;
    flex-direction: column;
    margin: 0;
    padding: 0;
    list-style: none;
  }

  .field {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: var(--space-2) var(--space-3);
    min-height: var(--touch-target);
    padding: var(--space-2) 0;
  }

  .field + .field {
    border-top: 1px solid var(--color-border);
  }

  .field.wide input {
    flex: 1 1 14rem;
  }

  .field.edited label::after {
    content: ' •';
    color: var(--color-accent-text);
  }

  .label {
    flex: 1 1 12rem;
    min-width: 0;
  }

  label {
    font-size: var(--text-sm);
    font-weight: var(--weight-medium);
  }

  .lock {
    margin-left: var(--space-2);
    padding: 0 var(--space-2);
    border-radius: var(--radius-pill);
    background: var(--color-surface-sunken);
    color: var(--color-text-muted);
    font-size: var(--text-xs);
  }

  .hint {
    margin: 0;
    color: var(--color-text-muted);
    font-size: var(--text-xs);
  }

  input[type='number'] {
    width: 6rem;
    text-align: right;
  }

  select {
    min-width: 9rem;
  }

  .disclosure {
    display: flex;
    align-items: center;
    justify-content: space-between;
    width: 100%;
    min-height: var(--touch-target);
    padding: 0;
    border: none;
    background: none;
    color: inherit;
    font: inherit;
    text-align: left;
    cursor: pointer;
  }

  .disclosure svg {
    width: 1.25rem;
    height: 1.25rem;
    fill: none;
    stroke: currentColor;
    stroke-width: 2;
    stroke-linecap: round;
    transition: rotate var(--duration-fast) var(--ease-out);
  }

  .disclosure[aria-expanded='true'] svg {
    rotate: 180deg;
  }

  .savebar {
    position: fixed;
    right: var(--space-4);
    bottom: var(--space-4);
    left: var(--space-4);
    z-index: 10;
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: var(--space-3);
    max-width: 40rem;
    margin: 0 auto;
    padding: var(--space-3) var(--space-4);
    border: 1px solid var(--color-border);
    border-radius: var(--radius-lg);
    background: var(--color-surface-raised);
    box-shadow: var(--shadow-lg, 0 8px 24px rgb(0 0 0 / 0.15));
    font-size: var(--text-sm);
    font-weight: var(--weight-semibold);
  }

  .actions {
    display: flex;
    gap: var(--space-2);
  }
</style>
