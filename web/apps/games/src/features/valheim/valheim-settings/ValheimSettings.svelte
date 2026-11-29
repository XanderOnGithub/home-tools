<!--
  A Valheim server's settings (phase 3): mods on or off, which world, the
  world modifiers (preset, combat, death penalty, resources, raids,
  portals, and a few switches). These are settings of its ZimaOS app, so
  saving restarts the server: the button says so and asks first. A copy
  of the settings before each change is kept (Undo below). Also lists
  the worlds and the image's own world backups, to download.
-->
<script lang="ts">
  import { onMount } from 'svelte'
  import { Card } from '@home-tools/ui/components/card'
  import { ConfirmDialog } from '@home-tools/ui/components/confirm-dialog'
  import { Skeleton, SkeletonGroup } from '@home-tools/ui/components/skeleton'
  import { ToggleSwitch } from '@home-tools/ui/components/toggle-switch'
  import { toast } from '@home-tools/ui/toast'
  import type { Server } from '@/features/servers'
  import { when } from '@/features/addons'
  import {
    getSettings,
    saveSettings,
    undoSettings,
    getValheim,
    backupUrl,
    PRESETS,
    MODIFIERS,
    KEYS,
    type Overview,
    type Settings,
    type SettingsView,
  } from '@/features/valheim'

  let { server }: { server: Server } = $props()

  let view = $state<SettingsView | null>(null)
  let files = $state<Overview | null>(null)
  let failed = $state(false)
  let draft = $state<Settings | null>(null)
  let newWorld = $state('')
  let saving = $state(false)
  let confirm = $state<ReturnType<typeof ConfirmDialog>>()
  let confirmUndo = $state<ReturnType<typeof ConfirmDialog>>()
  let undoing = $state<{ id: string; label: string } | null>(null)

  const NEW = '\u0000new'

  let online = $derived(server.players?.online ?? 0)
  let worldChoice = $derived(draft && files?.worlds.some((w) => w.name === draft!.world) ? draft.world : NEW)
  let dirty = $derived(!!draft && !!view?.settings && JSON.stringify(normal(draft)) !== JSON.stringify(normal(view.settings)))

  function normal(s: Settings) {
    const modifiers = Object.fromEntries(Object.entries(s.modifiers).filter(([, v]) => v).sort())
    return { ...s, modifiers, keys: [...s.keys].sort() }
  }

  async function load() {
    try {
      ;[view, files] = await Promise.all([getSettings(server.id), getValheim(server.id).catch(() => null)])
      draft = view.settings ? structuredClone($state.snapshot(view.settings)) : null
      if (draft) newWorld = files?.worlds.some((w) => w.name === draft!.world) ? '' : draft.world
      failed = false
    } catch (err) {
      console.error('Loading settings failed:', err)
      failed = true
    }
  }

  onMount(load)

  async function save() {
    if (!draft) return
    saving = true
    try {
      const res = await saveSettings(server.id, normal(draft))
      toast(res.changed.length ? `${res.changed.join(' · ')}. ${server.name} is restarting.` : 'Nothing changed')
      await load()
    } catch (err) {
      toast.error((err as Error).message)
    } finally {
      saving = false
    }
  }

  async function undo() {
    if (!undoing) return
    saving = true
    try {
      const res = await undoSettings(server.id, undoing.id)
      toast(`${res.changed.join(' · ')}. ${server.name} is restarting.`)
      await load()
    } catch (err) {
      toast.error((err as Error).message)
    } finally {
      saving = false
      undoing = null
    }
  }

  function toggleKey(key: string, on: boolean) {
    if (!draft) return
    draft.keys = on ? [...draft.keys.filter((k) => k !== key), key] : draft.keys.filter((k) => k !== key)
  }

  function mb(bytes: number) {
    return bytes > 1 << 30 ? `${(bytes / (1 << 30)).toFixed(1)} GB` : `${Math.max(0.1, bytes / (1 << 20)).toFixed(1)} MB`
  }

  const restartWarning = $derived(
    `${server.name} restarts to use them${online ? `, and the ${online} ${online === 1 ? 'person' : 'people'} playing are disconnected` : ''}. The world is saved first. A copy of the old settings is kept, so you can undo this.`,
  )
</script>

{#if failed && !view}
  <p class="notice">Couldn't load the settings. <button type="button" class="link" onclick={load}>Try again</button></p>
{:else if !view}
  <SkeletonGroup label="the settings">
    <Skeleton height="16rem" radius="lg" />
    <Skeleton height="10rem" radius="lg" />
  </SkeletonGroup>
{:else}
  <div class="grid">
    <Card>
      <section aria-labelledby="vh-server">
        <h2 id="vh-server">Server</h2>
        {#if !view.available || !draft}
          <p class="muted">{view.hint}</p>
        {:else}
          <p class="muted">Settings of the {view.app} app on ZimaOS. Saving restarts the server.</p>
          <ul>
            <li class="field">
              <div class="label">
                <span class="name">Mods</span>
                <p class="hint">Loads the mods under Mods (BepInEx). Players need the same mods.</p>
              </div>
              <ToggleSwitch checked={draft.mods} label="Mods" busy={saving} onchange={(on) => (draft!.mods = on)} />
            </li>
            <li class="field">
              <div class="label">
                <label for="vh-world">World</label>
                <p class="hint">A new name starts a new world; the others stay.</p>
              </div>
              <select
                id="vh-world"
                value={worldChoice}
                disabled={saving}
                onchange={(e) => {
                  const v = e.currentTarget.value
                  if (v === NEW) draft!.world = newWorld || ''
                  else draft!.world = v
                }}
              >
                {#each files?.worlds ?? [] as w (w.name)}<option value={w.name}>{w.name}</option>{/each}
                <option value={NEW}>New world…</option>
              </select>
              {#if worldChoice === NEW}
                <input
                  class="wide"
                  placeholder="New world's name"
                  maxlength="32"
                  bind:value={newWorld}
                  oninput={() => (draft!.world = newWorld)}
                  aria-label="New world's name"
                />
              {/if}
            </li>
          </ul>
        {/if}
      </section>
    </Card>

    {#if view.available && draft}
      <Card>
        <section aria-labelledby="vh-mods">
          <h2 id="vh-mods">World modifiers</h2>
          <p class="muted">Like the game's own world settings menu.</p>
          <ul>
            <li class="field">
              <label for="vh-preset">Preset</label>
              <select id="vh-preset" bind:value={draft.preset} disabled={saving}>
                {#each PRESETS as [v, l] (v)}<option value={v}>{l}</option>{/each}
              </select>
            </li>
            {#each MODIFIERS as m (m.key)}
              <li class="field">
                <label for="vh-{m.key}">{m.label}</label>
                <select
                  id="vh-{m.key}"
                  value={draft.modifiers[m.key] ?? ''}
                  disabled={saving}
                  onchange={(e) => (draft!.modifiers = { ...draft!.modifiers, [m.key]: e.currentTarget.value })}
                >
                  {#each m.options as [v, l] (v)}<option value={v}>{l}</option>{/each}
                </select>
              </li>
            {/each}
            {#each KEYS as [key, label, help] (key)}
              <li class="field">
                <div class="label">
                  <span class="name">{label}</span>
                  <p class="hint">{help}</p>
                </div>
                <ToggleSwitch checked={draft.keys.includes(key)} {label} busy={saving} onchange={(on) => toggleKey(key, on)} />
              </li>
            {/each}
          </ul>
        </section>
      </Card>
    {/if}

    {#if files?.files}
      <Card>
        <section aria-labelledby="vh-worlds">
          <h2 id="vh-worlds">Worlds <span class="count">{files.worlds.length}</span></h2>
          {#if files.worlds.length === 0}
            <p class="muted">No worlds yet: the server makes one when it first starts.</p>
          {:else}
            <ul>
              {#each files.worlds as w (w.name)}
                <li class="row">
                  <div class="who">
                    <span class="name">{w.name}</span>
                    <span class="meta">{mb(w.size)} · saved {when(w.modified)}</span>
                  </div>
                  {#if view.settings?.world === w.name}<span class="badge">In use</span>{/if}
                </li>
              {/each}
            </ul>
          {/if}
        </section>
      </Card>

      <Card>
        <section aria-labelledby="vh-backups">
          <h2 id="vh-backups">World backups <span class="count">{files.backups.length}</span></h2>
          <p class="muted">Made by the server itself, every hour by default.</p>
          {#if files.backups.length === 0}
            <p class="muted">None yet.</p>
          {:else}
            <ul>
              {#each files.backups.slice(0, 10) as b (b.file)}
                <li class="row">
                  <div class="who">
                    <span class="name">{when(b.modified)}</span>
                    <span class="meta">{b.file} · {mb(b.size)}</span>
                  </div>
                  <a class="btn btn-quiet btn-sm" href={backupUrl(server.id, b.file)} download>Download</a>
                </li>
              {/each}
            </ul>
          {/if}
        </section>
      </Card>
    {/if}

    {#if view.history.length}
      <Card>
        <section aria-labelledby="vh-history">
          <h2 id="vh-history">Settings history</h2>
          <ul>
            {#each view.history as c (c.id)}
              <li class="row">
                <div class="who">
                  <span class="name">{c.label}</span>
                  <span class="meta">{when(c.at)}</span>
                </div>
                <button
                  type="button"
                  class="btn btn-secondary btn-sm"
                  disabled={saving || !view.available}
                  onclick={() => {
                    undoing = { id: c.id, label: c.label }
                    confirmUndo?.open()
                  }}>Undo</button
                >
              </li>
            {/each}
          </ul>
        </section>
      </Card>
    {/if}
  </div>

  {#if dirty}
    <div class="savebar" role="region" aria-label="Unsaved changes">
      <span>Saving restarts {server.name}</span>
      <div class="actions">
        <button type="button" class="btn btn-quiet" disabled={saving} onclick={load}>Discard</button>
        <button type="button" class="btn btn-primary" disabled={saving || !draft?.world} aria-busy={saving} onclick={() => confirm?.open()}>
          {saving ? 'Saving…' : 'Save and restart'}
        </button>
      </div>
    </div>
  {/if}
{/if}

<ConfirmDialog bind:this={confirm} title="Save and restart {server.name}?" message={restartWarning} cancelLabel="Not now" confirmLabel="Save and restart" onconfirm={save} />
<ConfirmDialog
  bind:this={confirmUndo}
  title="Undo “{undoing?.label}”?"
  message={restartWarning}
  cancelLabel="Not now"
  confirmLabel="Undo and restart"
  onconfirm={undo}
/>

<style>
  .grid {
    display: grid;
    gap: var(--space-4);
    align-items: start;
    padding-bottom: 5rem;
  }

  @media (min-width: 56rem) {
    .grid {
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

  .muted,
  .hint {
    margin: 0;
    color: var(--color-text-muted);
    font-size: var(--text-sm);
  }

  .hint {
    font-size: var(--text-xs);
  }

  .notice {
    padding: var(--space-3) var(--space-4);
    border-radius: var(--radius-lg);
    background: var(--color-warning-subtle);
    font-size: var(--text-sm);
  }

  ul {
    display: flex;
    flex-direction: column;
    margin: 0;
    padding: 0;
    list-style: none;
  }

  .field,
  .row {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: var(--space-2) var(--space-3);
    min-height: var(--touch-target);
    padding: var(--space-2) 0;
  }

  .field + .field,
  .row + .row {
    border-top: 1px solid var(--color-border);
  }

  .label,
  .who {
    display: flex;
    flex: 1 1 12rem;
    flex-direction: column;
    min-width: 0;
  }

  label,
  .name {
    font-size: var(--text-sm);
    font-weight: var(--weight-medium);
    overflow-wrap: anywhere;
  }

  .meta {
    color: var(--color-text-muted);
    font-size: var(--text-xs);
    overflow-wrap: anywhere;
  }

  select {
    min-width: 9rem;
  }

  .wide {
    flex: 1 1 100%;
  }

  .badge {
    padding: 0 var(--space-2);
    border-radius: var(--radius-full);
    background: var(--color-accent-subtle, var(--color-surface-sunken));
    color: var(--color-accent-text);
    font-size: var(--text-xs);
    font-weight: var(--weight-semibold);
  }

  .link {
    padding: 0;
    border: none;
    background: none;
    color: var(--color-accent-text);
    font: inherit;
    font-weight: var(--weight-semibold);
    text-decoration: underline;
    cursor: pointer;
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
