<!--
  A Valheim server's people (phase 3): Admins · Whitelist · Banned, each
  a list of Steam accounts with their names and pictures (looked up by
  our server). Add someone by pasting their Steam profile link or ID.
  Each change keeps a copy of the list (Undo under Mods → History) and
  applies when the server restarts; the banner offers that restart.
-->
<script lang="ts">
  import { onMount } from 'svelte'
  import { Card } from '@home-tools/ui/components/card'
  import { Skeleton } from '@home-tools/ui/components/skeleton'
  import { toast } from '@home-tools/ui/toast'
  import type { Server } from '@/features/servers'
  import { AddonIcon } from '@/features/addons/addon-icon'
  import { RestartBanner } from '@/features/addons/restart-banner'
  import { getValheim, addTo, removeFrom, resolveSteam, avatarUrl, LISTS, type ListKey, type Overview, type Person } from '@/features/valheim'

  let { server, overview = $bindable(null) }: { server: Server; overview?: Overview | null } = $props()

  let failed = $state(false)
  let tab = $state<ListKey>('admins')
  let input = $state('')
  let adding = $state(false)
  let working = $state<string | null>(null)
  let changedHere = $state(false)

  let list = $derived(overview?.lists[tab] ?? [])
  let current = $derived(LISTS.find((l) => l.key === tab)!)
  let canWrite = $derived(!!overview?.writable)

  export async function load() {
    try {
      overview = await getValheim(server.id)
      failed = false
    } catch (err) {
      console.error('Loading Valheim failed:', err)
      failed = true
    }
  }

  onMount(load)

  async function add(e: SubmitEvent) {
    e.preventDefault()
    if (!input.trim()) return
    adding = true
    try {
      const who = await resolveSteam(input.trim())
      const res = await addTo(server.id, tab, who.id)
      toast(res.changed.join(' · ') || `${who.name ?? who.id} is already on it`)
      input = ''
      changedHere = res.changed.length > 0 || changedHere
      await load()
    } catch (err) {
      toast.error((err as Error).message)
    } finally {
      adding = false
    }
  }

  async function remove(p: Person) {
    working = p.id
    try {
      const res = await removeFrom(server.id, tab, p.id)
      toast(res.changed.join(' · ') || 'Done')
      changedHere = true
      await load()
    } catch (err) {
      toast.error((err as Error).message)
    } finally {
      working = null
    }
  }
</script>

<Card>
  <section aria-labelledby="vh-players">
    <h2 id="vh-players">People</h2>

    {#if failed && !overview}
      <p class="muted">Couldn't load the lists. <button type="button" class="link" onclick={load}>Try again</button></p>
    {:else if !overview}
      <Skeleton height="10rem" radius="lg" />
    {:else if !overview.files}
      <p class="muted">{overview.files_hint}</p>
    {:else}
      {#if overview.restart_needed || (changedHere && server.state?.running)}
        <RestartBanner {server} onrestarted={load} />
      {/if}
      {#if !overview.writable}<p class="notice">{overview.writable_hint}</p>{/if}

      <div class="tabs" role="tablist" aria-label="Lists">
        {#each LISTS as l (l.key)}
          <button type="button" role="tab" aria-selected={tab === l.key} onclick={() => (tab = l.key)}>
            {l.label} <span class="count">{overview.lists[l.key].length}</span>
          </button>
        {/each}
      </div>
      <p class="muted">{current.help}</p>

      <form class="add" onsubmit={add}>
        <label class="visually-hidden" for="vh-add">Steam profile link or ID</label>
        <input
          id="vh-add"
          bind:value={input}
          placeholder="Steam profile link or ID"
          autocomplete="off"
          disabled={!canWrite || adding}
        />
        <button type="submit" class="btn btn-primary" disabled={!canWrite || adding || !input.trim()} aria-busy={adding}>
          {adding ? 'Adding…' : 'Add'}
        </button>
      </form>

      {#if list.length === 0}
        <p class="muted empty">{current.empty}</p>
      {:else}
        <ul>
          {#each list as p (p.id)}
            <li class="row">
              <AddonIcon src={avatarUrl(p.id)} title={p.name ?? '?'} round />
              <div class="who">
                <span class="name">{p.name ?? 'Steam account'}</span>
                <span class="meta">{p.id}</span>
              </div>
              <button
                type="button"
                class="btn btn-quiet btn-sm"
                disabled={!canWrite || !!working}
                aria-busy={working === p.id}
                onclick={() => remove(p)}
              >
                {tab === 'banned' ? 'Unban' : 'Remove'}
              </button>
            </li>
          {/each}
        </ul>
      {/if}
    {/if}
  </section>
</Card>

<style>
  section {
    display: flex;
    flex-direction: column;
    gap: var(--space-3);
  }

  h2 {
    font-size: var(--text-md);
  }

  .tabs {
    display: flex;
    gap: 0.125rem;
    align-self: flex-start;
    max-width: 100%;
    padding: 0.1875rem;
    overflow-x: auto;
    border-radius: var(--radius-md);
    background: var(--color-surface-sunken);
  }

  .tabs button {
    display: inline-flex;
    flex: none;
    align-items: center;
    gap: var(--space-1);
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

  .tabs button[aria-selected='true'] {
    background: var(--color-surface);
    color: var(--color-text);
    box-shadow: var(--shadow-sm);
  }

  .count {
    color: var(--color-text-muted);
    font-weight: var(--weight-medium);
  }

  .muted {
    margin: 0;
    color: var(--color-text-muted);
    font-size: var(--text-sm);
  }

  .empty {
    padding: var(--space-2) 0;
  }

  .notice {
    margin: 0;
    padding: var(--space-3) var(--space-4);
    border-radius: var(--radius-lg);
    background: var(--color-warning-subtle);
    font-size: var(--text-sm);
  }

  .add {
    display: flex;
    gap: var(--space-2);
  }

  .add input {
    flex: 1;
    min-width: 0;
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
    color: var(--color-text-muted);
    font-size: var(--text-xs);
    font-variant-numeric: tabular-nums;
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
</style>
