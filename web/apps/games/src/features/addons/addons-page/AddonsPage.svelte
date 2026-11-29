<!--
  A Minecraft server's add-ons (decision #70), in three views:
  - Installed: plugins or mods, datapacks and the resource pack, named
    from Modrinth by their hash, with "Update" when a newer version fits
    this server; removing asks first (the file goes to a backup).
  - Find: Modrinth's catalog for exactly this server (its software and
    version), most downloaded first or by search; Add brings required
    dependencies along.
  - History: every change with Undo.
  Nothing restarts: a banner offers the restart once something changed.
-->
<script lang="ts">
  import { onMount } from 'svelte'
  import { Card } from '@home-tools/ui/components/card'
  import { ConfirmDialog } from '@home-tools/ui/components/confirm-dialog'
  import { EmptyState } from '@home-tools/ui/components/empty-state'
  import { Skeleton, SkeletonGroup } from '@home-tools/ui/components/skeleton'
  import { toast } from '@home-tools/ui/toast'
  import type { Server } from '@/features/servers'
  import {
    getContent,
    getBackups,
    search,
    install,
    update,
    remove,
    restore,
    compact,
    when,
    SOFTWARE,
    type Backup,
    type Content,
    type Hit,
    type Item,
    type Kind,
  } from '@/features/addons'
  import { AddonIcon } from '@/features/addons/addon-icon'
  import { RestartBanner } from '@/features/addons/restart-banner'

  let { server }: { server: Server } = $props()

  type View = 'installed' | 'find' | 'history'

  let content = $state<Content | null>(null)
  let failed = $state(false)
  let view = $state<View>('installed')
  let working = $state<string | null>(null) // what's being changed
  let changedHere = $state(false)

  // Find
  let kind = $state<Kind>('plugin')
  let query = $state('')
  let hits = $state<Hit[]>([])
  let total = $state(0)
  let searching = $state(false)
  let searchError = $state<string | null>(null)
  let timer: ReturnType<typeof setTimeout> | undefined

  // History
  let backups = $state<Backup[] | null>(null)

  let confirmRemove = $state<ReturnType<typeof ConfirmDialog>>()
  let removing = $state<{ kind: Kind; file: string; title: string } | null>(null)

  let p = $derived(content?.platform)
  let mainKind = $derived<Kind | null>(p?.kind ?? null)
  let mainLabel = $derived(p?.kind === 'mod' ? 'Mods' : 'Plugins')
  let canWrite = $derived(!!content?.writable)
  let main = $derived(content?.items.filter((i) => i.kind !== 'datapack') ?? [])
  let datapacks = $derived(content?.items.filter((i) => i.kind === 'datapack') ?? [])
  let updates = $derived(content?.items.filter((i) => i.update) ?? [])
  let kinds = $derived(
    [
      ...(mainKind ? [{ id: mainKind, label: mainLabel }] : []),
      { id: 'datapack' as Kind, label: 'Datapacks' },
      { id: 'resourcepack' as Kind, label: 'Resource packs' },
    ] as { id: Kind; label: string }[],
  )
  let platformLabel = $derived(p ? `${SOFTWARE[p.software]} ${p.version ?? '(version unknown)'}` : '')

  async function load() {
    try {
      content = await getContent(server.id)
      failed = false
      if (content.platform.kind && kind !== 'datapack' && kind !== 'resourcepack') kind = content.platform.kind
    } catch (err) {
      console.error('Loading add-ons failed:', err)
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
      const res = await search(server.id, kind, query.trim(), more ? hits.length : 0)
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

  function pickKind(k: Kind) {
    kind = k
    hits = []
    runSearch()
  }

  async function apply(label: string, fn: () => Promise<{ changed: string[] }>) {
    working = label
    try {
      const res = await fn()
      toast(res.changed.join(' · ') || 'Done')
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

  async function add(hit: Hit) {
    if (await apply(hit.project_id, () => install(server.id, kind, hit.project_id))) {
      hits = hits.map((h) => (h.project_id === hit.project_id ? { ...h, installed: true } : h))
    }
  }

  function askRemove(k: Kind, file: string, title: string) {
    removing = { kind: k, file, title }
    confirmRemove?.open()
  }

  function title(i: Item) {
    return i.project?.title ?? i.file.replace(/\.(jar|zip)$/i, '')
  }

  function size(bytes: number) {
    return bytes > 1 << 20 ? `${(bytes / (1 << 20)).toFixed(1)} MB` : `${Math.max(1, Math.round(bytes / 1024))} KB`
  }
</script>

{#if failed && !content}
  <EmptyState title="Couldn't load the add-ons" description="The server didn't answer.">
    {#snippet action()}<button type="button" class="btn btn-secondary" onclick={load}>Try again</button>{/snippet}
  </EmptyState>
{:else if !content}
  <SkeletonGroup label="the add-ons">
    <Skeleton height="3rem" radius="lg" />
    <Skeleton height="16rem" radius="lg" />
  </SkeletonGroup>
{:else if !content.files}
  <EmptyState title="Home Tools can't see this server's files yet" description={content.files_hint ?? ''} />
{:else}
  {#if content.restart_needed || (changedHere && server.state?.running)}
    <RestartBanner {server} onrestarted={load} />
  {/if}
  {#if !content.writable}
    <p class="notice">{content.writable_hint}</p>
  {/if}
  {#if content.modrinth_error}
    <p class="notice">{content.modrinth_error}</p>
  {/if}

  <div class="bar">
    <div class="views" role="tablist" aria-label="Add-ons">
      {#each [['installed', 'Installed'], ['find', 'Find more'], ['history', 'History']] as [v, label] (v)}
        <button type="button" role="tab" aria-selected={view === v} onclick={() => show(v as View)}>
          {label}
          {#if v === 'installed' && updates.length}<span class="dot">{updates.length} {updates.length === 1 ? 'update' : 'updates'}</span>{/if}
        </button>
      {/each}
    </div>
    <span class="platform" title="Only add-ons for this software and version are offered">{platformLabel}</span>
  </div>

  {#if view === 'installed'}
    <div class="stack">
      {#if mainKind}
        <Card>
          <section class="list-section" aria-labelledby="main-title">
            <div class="section-head">
              <h2 id="main-title">{mainLabel} <span class="count">{main.length}</span></h2>
              {#if updates.filter((u) => u.kind !== 'datapack').length > 1 && canWrite}
                <button
                  type="button"
                  class="btn btn-secondary btn-sm"
                  disabled={!!working}
                  onclick={async () => {
                    for (const u of updates) await apply(u.file, () => update(server.id, u.kind, u.file))
                  }}>Update all</button
                >
              {/if}
            </div>
            {#if main.length === 0}
              <p class="empty">No {mainLabel.toLowerCase()} yet. <button type="button" class="link" onclick={() => show('find')}>Find some</button></p>
            {:else}
              <ul>
                {#each main as item (item.file)}
                  {@render row(item)}
                {/each}
              </ul>
            {/if}
          </section>
        </Card>
      {/if}

      <Card>
        <section class="list-section" aria-labelledby="dp-title">
          <div class="section-head">
            <h2 id="dp-title">Datapacks <span class="count">{datapacks.length}</span></h2>
          </div>
          {#if datapacks.length === 0}
            <p class="empty">
              Datapacks change recipes, add structures and more, without mods.
              <button type="button" class="link" onclick={() => { show('find'); pickKind('datapack') }}>Find some</button>
            </p>
          {:else}
            <ul>
              {#each datapacks as item (item.file)}
                {@render row(item)}
              {/each}
            </ul>
          {/if}
        </section>
      </Card>

      <Card>
        <section class="list-section" aria-labelledby="rp-title">
          <div class="section-head"><h2 id="rp-title">Resource pack</h2></div>
          {#if content.resource_pack}
            <ul>
              <li class="row">
                <AddonIcon url={content.resource_pack.project?.icon_url} title={content.resource_pack.project?.title ?? 'Pack'} />
                <div class="who">
                  <span class="name">{content.resource_pack.project?.title ?? 'A resource pack'}</span>
                  <span class="meta">Offered to everyone who joins</span>
                </div>
                <button
                  type="button"
                  class="btn btn-quiet btn-sm"
                  disabled={!canWrite || !!working}
                  onclick={() => askRemove('resourcepack', '', content!.resource_pack!.project?.title ?? 'the resource pack')}>Remove</button
                >
              </li>
            </ul>
          {:else}
            <p class="empty">
              None. Players can be offered one when they join.
              <button type="button" class="link" onclick={() => { show('find'); pickKind('resourcepack') }}>Pick one</button>
            </p>
          {/if}
        </section>
      </Card>
    </div>
  {:else if view === 'find'}
    <div class="find">
      <div class="segmented" role="radiogroup" aria-label="What to find">
        {#each kinds as k (k.id)}
          <button type="button" role="radio" aria-checked={kind === k.id} onclick={() => pickKind(k.id)}>{k.label}</button>
        {/each}
      </div>
      <label class="visually-hidden" for="addon-search">Search Modrinth</label>
      <input
        id="addon-search"
        type="search"
        bind:value={query}
        oninput={typed}
        placeholder="Search Modrinth for {kinds.find((k) => k.id === kind)?.label.toLowerCase()}"
        autocomplete="off"
      />
      {#if !p?.version}
        <p class="notice">Home Tools doesn't know this server's Minecraft version yet, so results may not fit. Start the server once.</p>
      {/if}
      {#if searchError}
        <p class="notice">{searchError}</p>
      {:else if searching && hits.length === 0}
        <SkeletonGroup label="results">
          <div class="grid">
            {#each [1, 2, 3, 4] as n (n)}<Skeleton height="8rem" radius="lg" />{/each}
          </div>
        </SkeletonGroup>
      {:else if hits.length === 0}
        <p class="empty">Nothing on Modrinth for {platformLabel} matches “{query}”.</p>
      {:else}
        <ul class="grid">
          {#each hits as hit (hit.project_id)}
            <li class="hit">
              <div class="hit-top">
                <AddonIcon url={hit.icon_url} title={hit.title} size="3rem" />
                <div class="who">
                  <span class="name">{hit.title}</span>
                  <span class="meta">by {hit.author} · {compact(hit.downloads)} downloads</span>
                </div>
              </div>
              <p class="desc">{hit.description}</p>
              <div class="hit-actions">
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
                    aria-busy={working === hit.project_id}
                    onclick={() => add(hit)}
                  >
                    {working === hit.project_id ? 'Adding…' : kind === 'resourcepack' ? 'Use this pack' : 'Add'}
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
        <p class="meta">Every change keeps a copy of what it replaced. Undo puts it back (also applies on restart).</p>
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

{#snippet row(item: Item)}
  <li class="row">
    <AddonIcon url={item.project?.icon_url} title={title(item)} />
    <div class="who">
      <span class="name">{title(item)}</span>
      <span class="meta">
        {item.version ? `Version ${item.version}` : 'Not from Modrinth'}{#if item.update}<span class="new">&nbsp;→ {item.update.version}</span>{/if} · {size(item.size)}
      </span>
    </div>
    {#if item.update}
      <button
        type="button"
        class="btn btn-primary btn-sm"
        disabled={!canWrite || !!working}
        aria-busy={working === item.file}
        onclick={() => apply(item.file, () => update(server.id, item.kind, item.file))}
      >
        {working === item.file ? 'Updating…' : 'Update'}
      </button>
    {/if}
    <button
      type="button"
      class="btn btn-icon"
      aria-label="Remove {title(item)}"
      disabled={!canWrite || !!working}
      onclick={() => askRemove(item.kind, item.file, title(item))}
    >
      <svg viewBox="0 0 24 24"><path d="M5 7h14 M10 7V4h4v3 M7 7l1 13h8l1-13" /></svg>
    </button>
  </li>
{/snippet}

<ConfirmDialog
  bind:this={confirmRemove}
  title="Remove {removing?.title}?"
  message="It's moved to a backup, so you can undo this under History. The server keeps it until it restarts."
  confirmLabel="Remove"
  danger
  onconfirm={() => removing && apply(removing.file || 'pack', () => remove(server.id, removing!.kind, removing!.file))}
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

  .views,
  .segmented {
    display: flex;
    gap: 0.125rem;
    padding: 0.1875rem;
    border-radius: var(--radius-md);
    background: var(--color-surface-sunken);
  }

  .views button,
  .segmented button {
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

  .views button[aria-selected='true'],
  .segmented button[aria-checked='true'] {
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
    border-radius: var(--radius-pill);
    background: var(--color-accent);
    color: var(--color-on-accent);
    font-size: var(--text-xs);
    text-align: center;
  }

  .platform {
    padding: var(--space-1) var(--space-3);
    border-radius: var(--radius-pill);
    background: var(--color-surface-sunken);
    color: var(--color-text-muted);
    font-size: var(--text-sm);
    font-weight: var(--weight-semibold);
  }

  .stack,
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

  .segmented {
    align-self: flex-start;
    flex-wrap: wrap;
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
