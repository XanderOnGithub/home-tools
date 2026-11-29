<!--
  A Valheim server's mods (phase 3), from Thunderstore, in three views:
  - Installed: what's in bepinex/plugins, with "Update" when Thunderstore
    has a newer version; removing asks first (the files go to a backup).
    Players need the same mods: "Copy mod list" gives them the list.
  - Find more: Thunderstore's Valheim mods, most downloaded first or by
    search; Add brings what a mod needs along.
  - History: every change (mods and the player lists) with Undo.
  Mods only load when they're on for the server (Settings).
-->
<script lang="ts">
  import { onMount } from 'svelte'
  import { Card } from '@home-tools/ui/components/card'
  import { ConfirmDialog } from '@home-tools/ui/components/confirm-dialog'
  import { EmptyState } from '@home-tools/ui/components/empty-state'
  import { Skeleton, SkeletonGroup } from '@home-tools/ui/components/skeleton'
  import { toast } from '@home-tools/ui/toast'
  import type { Server } from '@/features/servers'
  import { getBackups, restore, compact, when, type Backup, type Change } from '@/features/addons'
  import { AddonIcon } from '@/features/addons/addon-icon'
  import { RestartBanner } from '@/features/addons/restart-banner'
  import { getMods, searchMods, addMod, removeMod, modIcon, type Mod, type ModHit, type Mods } from '@/features/valheim'

  let { server }: { server: Server } = $props()

  type View = 'installed' | 'find' | 'history'

  let mods = $state<Mods | null>(null)
  let failed = $state(false)
  let view = $state<View>('installed')
  let working = $state<string | null>(null)
  let changedHere = $state(false)

  let query = $state('')
  let hits = $state<ModHit[]>([])
  let total = $state(0)
  let searching = $state(false)
  let searchError = $state<string | null>(null)
  let timer: ReturnType<typeof setTimeout> | undefined

  let backups = $state<Backup[] | null>(null)

  let confirmRemove = $state<ReturnType<typeof ConfirmDialog>>()
  let removing = $state<Mod | null>(null)

  let canWrite = $derived(!!mods?.writable)
  let updates = $derived(mods?.items.filter((i) => i.update) ?? [])
  let items = $derived([...(mods?.items ?? [])].sort((a, b) => title(a).localeCompare(title(b))))

  async function load() {
    try {
      mods = await getMods(server.id)
      failed = false
    } catch (err) {
      console.error('Loading mods failed:', err)
      failed = true
    }
  }

  onMount(load)

  async function loadBackups() {
    try {
      backups = await getBackups(server.id)
    } catch {
      backups = []
    }
  }

  function show(v: View) {
    view = v
    if (v === 'find' && hits.length === 0) runSearch()
    if (v === 'history') loadBackups()
  }

  async function runSearch(more = false) {
    searching = true
    searchError = null
    try {
      const res = await searchMods(server.id, query.trim(), more ? hits.length : 0)
      hits = more ? [...hits, ...res.hits] : res.hits
      total = res.total
    } catch (err) {
      searchError = (err as Error).message
      if (!more) hits = []
    } finally {
      searching = false
    }
  }

  function typed() {
    clearTimeout(timer)
    timer = setTimeout(() => runSearch(), 350)
  }

  async function apply(label: string, fn: () => Promise<Change | { changed: string[] }>) {
    working = label
    try {
      const res = await fn()
      toast(res.changed.join(' · ') || 'Nothing to change')
      changedHere = true
      await load()
      if (view === 'history') await loadBackups()
      return true
    } catch (err) {
      toast.error((err as Error).message)
      return false
    } finally {
      working = null
    }
  }

  async function add(hit: ModHit) {
    if (await apply(hit.full_name, () => addMod(server.id, hit.full_name))) {
      hits = hits.map((h) => (h.full_name === hit.full_name ? { ...h, installed: true } : h))
    }
  }

  function title(m: Mod) {
    return m.package?.name.replaceAll('_', ' ') ?? m.full_name?.split('-').slice(1).join('-').replaceAll('_', ' ') ?? m.file.replace(/\.dll$/i, '')
  }

  function size(bytes: number) {
    return bytes > 1 << 20 ? `${(bytes / (1 << 20)).toFixed(1)} MB` : `${Math.max(1, Math.round(bytes / 1024))} KB`
  }

  async function copyList() {
    const lines = (mods?.items ?? [])
      .filter((m) => m.full_name)
      .map((m) => `${m.full_name} ${m.version ?? ''}  https://thunderstore.io/c/valheim/p/${m.full_name!.replace('-', '/')}/`)
    try {
      await navigator.clipboard.writeText(lines.join('\n'))
      toast('Copied. Friends add the same mods in r2modman or Thunderstore Mod Manager.')
    } catch {
      toast.error('Couldn’t copy; your browser blocked it')
    }
  }
</script>

{#if failed && !mods}
  <EmptyState title="Couldn't load the mods" description="The server didn't answer.">
    {#snippet action()}<button type="button" class="btn btn-secondary" onclick={load}>Try again</button>{/snippet}
  </EmptyState>
{:else if !mods}
  <SkeletonGroup label="the mods">
    <Skeleton height="3rem" radius="lg" />
    <Skeleton height="16rem" radius="lg" />
  </SkeletonGroup>
{:else}
  {#if mods.restart_needed || (changedHere && server.state?.running)}
    <RestartBanner {server} onrestarted={load} />
  {/if}
  {#if !mods.enabled}
    <p class="notice">
      Mods are off for this server, so it won't load them yet.
      <a href="/servers/{encodeURIComponent(server.id)}/settings">Turn them on in Settings</a>.
    </p>
  {/if}
  {#if !mods.writable}<p class="notice">{mods.writable_hint}</p>{/if}
  {#if mods.store_error}<p class="notice">{mods.store_error}</p>{/if}

  <div class="bar">
    <div class="views" role="tablist" aria-label="Mods">
      {#each [['installed', 'Installed'], ['find', 'Find more'], ['history', 'History']] as [v, label] (v)}
        <button type="button" role="tab" aria-selected={view === v} onclick={() => show(v as View)}>
          {label}
          {#if v === 'installed' && updates.length}<span class="dot">{updates.length} {updates.length === 1 ? 'update' : 'updates'}</span>{/if}
        </button>
      {/each}
    </div>
    <span class="platform" title="Valheim mods run on BepInEx">Thunderstore · BepInEx</span>
  </div>

  {#if view === 'installed'}
    <Card>
      <section class="list-section" aria-labelledby="mods-title">
        <div class="section-head">
          <h2 id="mods-title">Mods <span class="count">{mods.items.length}</span></h2>
          <div class="head-actions">
            {#if updates.length > 1 && canWrite}
              <button
                type="button"
                class="btn btn-secondary btn-sm"
                disabled={!!working}
                onclick={async () => {
                  for (const u of updates) await apply(u.full_name!, () => addMod(server.id, u.full_name!))
                }}>Update all</button
              >
            {/if}
            {#if mods.items.some((m) => m.full_name)}
              <button type="button" class="btn btn-quiet btn-sm" onclick={copyList}>Copy mod list</button>
            {/if}
          </div>
        </div>
        {#if mods.items.length === 0}
          <p class="empty">No mods yet. <button type="button" class="link" onclick={() => show('find')}>Find some</button></p>
        {:else}
          <p class="meta">Most mods need to be on every player's PC too: “Copy mod list” gives your friends the list.</p>
          <ul>
            {#each items as m (m.file)}
              <li class="row">
                <AddonIcon src={modIcon(m.package?.icon)} title={title(m)} />
                <div class="who">
                  <span class="name">{title(m)}</span>
                  <span class="meta">
                    {m.version ? `Version ${m.version}` : 'Not from Thunderstore'}{#if m.update}<span class="new">&nbsp;→ {m.update}</span>{/if} · {size(m.size)}{#if m.needed_by?.length}
                      · needed by {m.needed_by.join(', ')}{/if}
                  </span>
                </div>
                {#if m.update}
                  <button
                    type="button"
                    class="btn btn-primary btn-sm"
                    disabled={!canWrite || !!working}
                    aria-busy={working === m.full_name}
                    onclick={() => apply(m.full_name!, () => addMod(server.id, m.full_name!))}
                  >
                    {working === m.full_name ? 'Updating…' : 'Update'}
                  </button>
                {/if}
                <button
                  type="button"
                  class="btn btn-icon"
                  aria-label="Remove {title(m)}"
                  disabled={!canWrite || !!working}
                  onclick={() => {
                    removing = m
                    confirmRemove?.open()
                  }}
                >
                  <svg viewBox="0 0 24 24"><path d="M5 7h14 M10 7V4h4v3 M7 7l1 13h8l1-13" /></svg>
                </button>
              </li>
            {/each}
          </ul>
        {/if}
      </section>
    </Card>
  {:else if view === 'find'}
    <div class="find">
      <label class="visually-hidden" for="mod-search">Search Thunderstore</label>
      <input id="mod-search" type="search" bind:value={query} oninput={typed} placeholder="Search Thunderstore for Valheim mods" autocomplete="off" />
      {#if searchError}
        <p class="notice">{searchError}</p>
      {:else if searching && hits.length === 0}
        <SkeletonGroup label="results">
          <div class="grid">
            {#each [1, 2, 3, 4] as n (n)}<Skeleton height="8rem" radius="lg" />{/each}
          </div>
        </SkeletonGroup>
      {:else if hits.length === 0}
        <p class="empty">No Valheim mods match “{query}”.</p>
      {:else}
        <ul class="grid">
          {#each hits as hit (hit.full_name)}
            <li class="hit">
              <div class="hit-top">
                <AddonIcon src={modIcon(hit.icon)} title={hit.name} size="3rem" />
                <div class="who">
                  <span class="name">{hit.name.replaceAll('_', ' ')}</span>
                  <span class="meta">by {hit.owner} · {compact(hit.downloads)} downloads</span>
                </div>
              </div>
              <p class="desc">{hit.description}</p>
              <div class="hit-actions">
                {#if hit.categories.includes('Server-side')}<span class="tag">Server-side</span>{/if}
                {#if hit.installed}
                  <span class="installed">
                    <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M5 12l5 5 9-10" /></svg>
                    Installed
                  </span>
                {:else}
                  <button
                    type="button"
                    class="btn btn-primary btn-sm"
                    disabled={!canWrite || !!working}
                    aria-busy={working === hit.full_name}
                    onclick={() => add(hit)}
                  >
                    {working === hit.full_name ? 'Adding…' : 'Add'}
                  </button>
                {/if}
              </div>
            </li>
          {/each}
        </ul>
        {#if hits.length < total}
          <button type="button" class="btn btn-secondary more" disabled={searching} onclick={() => runSearch(true)}>
            {searching ? 'Loading…' : 'Show more'}
          </button>
        {/if}
      {/if}
    </div>
  {:else}
    <Card>
      <section class="list-section" aria-labelledby="history-title">
        <div class="section-head"><h2 id="history-title">Changes</h2></div>
        <p class="meta">Mods and the player lists. Every change keeps a copy of what it replaced; Undo puts it back (also applies on restart).</p>
        {#if backups === null}
          <Skeleton height="6rem" radius="lg" />
        {:else if backups.length === 0}
          <p class="empty">No changes made from Home Tools yet.</p>
        {:else}
          <ul>
            {#each backups as b (b.id)}
              <li class="row">
                <div class="who">
                  <span class="name">{b.label}</span>
                  <span class="meta">{when(b.at)}</span>
                </div>
                <button
                  type="button"
                  class="btn btn-secondary btn-sm"
                  disabled={!canWrite || !!working}
                  aria-busy={working === b.id}
                  onclick={() => apply(b.id, () => restore(server.id, b.id))}>Undo</button
                >
              </li>
            {/each}
          </ul>
        {/if}
      </section>
    </Card>
  {/if}
{/if}

<ConfirmDialog
  bind:this={confirmRemove}
  title="Remove {removing ? title(removing) : ''}?"
  message={removing?.needed_by?.length
    ? `${removing.needed_by.join(', ')} needs it and may stop working. It's moved to a backup, so you can undo this under History.`
    : "It's moved to a backup, so you can undo this under History. Its settings file stays. The server keeps it until it restarts."}
  confirmLabel="Remove"
  danger
  onconfirm={() => removing && apply(removing.file, () => removeMod(server.id, removing!.file))}
/>

<style>
  .notice {
    margin: 0 0 var(--space-4);
    padding: var(--space-3) var(--space-4);
    border-radius: var(--radius-lg);
    background: var(--color-warning-subtle);
    color: var(--color-text);
    font-size: var(--text-sm);
  }

  .bar {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: var(--space-3);
    margin-bottom: var(--space-4);
  }

  .views {
    display: flex;
    gap: 0.125rem;
    padding: 0.1875rem;
    border-radius: var(--radius-md);
    background: var(--color-surface-sunken);
  }

  .views button {
    display: inline-flex;
    align-items: center;
    gap: var(--space-2);
    min-height: 2.5rem;
    padding: 0 var(--space-3);
    border: none;
    border-radius: calc(var(--radius-md) - 0.125rem);
    background: none;
    color: var(--color-text-muted);
    font: inherit;
    font-size: var(--text-sm);
    font-weight: var(--weight-semibold);
    cursor: pointer;
  }

  .views button[aria-selected='true'] {
    background: var(--color-surface);
    color: var(--color-text);
    box-shadow: var(--shadow-sm);
  }

  .new {
    color: var(--color-accent-text);
    font-weight: var(--weight-semibold);
  }

  .dot {
    min-width: 1.25rem;
    padding: 0 0.375rem;
    border-radius: var(--radius-full);
    background: var(--color-accent);
    color: var(--color-on-accent);
    font-size: var(--text-xs);
    text-align: center;
  }

  .platform {
    padding: var(--space-1) var(--space-3);
    border-radius: var(--radius-full);
    background: var(--color-surface-sunken);
    color: var(--color-text-muted);
    font-size: var(--text-sm);
    font-weight: var(--weight-semibold);
  }

  .find {
    display: flex;
    flex-direction: column;
    gap: var(--space-4);
  }

  .list-section {
    display: flex;
    flex-direction: column;
    gap: var(--space-3);
  }

  .section-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: var(--space-3);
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

  .row {
    display: flex;
    align-items: center;
    gap: var(--space-3);
    min-height: 3.5rem;
    padding: var(--space-2) 0;
  }

  .row + .row {
    border-top: 1px solid var(--color-border);
  }

  .who {
    display: flex;
    flex: 1;
    flex-direction: column;
    min-width: 0;
  }

  .name {
    font-size: var(--text-sm);
    font-weight: var(--weight-semibold);
    overflow-wrap: anywhere;
  }

  .meta {
    margin: 0;
    color: var(--color-text-muted);
    font-size: var(--text-xs);
  }

  .empty {
    margin: 0;
    padding: var(--space-3) 0;
    color: var(--color-text-muted);
    font-size: var(--text-sm);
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

  .btn-icon svg {
    fill: none;
    stroke: currentColor;
    stroke-width: 2;
    stroke-linecap: round;
    stroke-linejoin: round;
  }

  .head-actions {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-2);
  }

  .tag {
    align-self: center;
    margin-right: auto;
    padding: 0 var(--space-2);
    border-radius: var(--radius-full);
    background: var(--color-surface-sunken);
    color: var(--color-text-muted);
    font-size: var(--text-xs);
    font-weight: var(--weight-semibold);
    line-height: 1.6;
  }

  .notice a {
    color: var(--color-accent-text);
    font-weight: var(--weight-semibold);
  }

  .grid {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(min(100%, 17rem), 1fr));
    gap: var(--space-3);
  }

  .hit {
    display: flex;
    flex-direction: column;
    gap: var(--space-3);
    padding: var(--space-4);
    border-radius: var(--radius-lg);
    background: var(--color-surface);
    box-shadow: var(--edge-card, none);
    border: 1px solid var(--color-border);
  }

  .hit-top {
    display: flex;
    align-items: center;
    gap: var(--space-3);
  }

  .desc {
    flex: 1;
    margin: 0;
    color: var(--color-text-muted);
    font-size: var(--text-sm);
    display: -webkit-box;
    -webkit-line-clamp: 3;
    line-clamp: 3;
    -webkit-box-orient: vertical;
    overflow: hidden;
  }

  .hit-actions {
    display: flex;
    justify-content: flex-end;
  }

  .installed {
    display: inline-flex;
    align-items: center;
    gap: var(--space-1);
    color: var(--color-success-text);
    font-size: var(--text-sm);
    font-weight: var(--weight-semibold);
  }

  .installed svg {
    width: 1rem;
    height: 1rem;
    fill: none;
    stroke: currentColor;
    stroke-width: 2.5;
    stroke-linecap: round;
    stroke-linejoin: round;
  }

  .more {
    align-self: center;
  }
</style>
