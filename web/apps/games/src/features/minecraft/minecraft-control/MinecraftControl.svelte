<!--
  Minecraft control on the server page (decision #69): a Players card with
  tabs (Online, Whitelist, Operators, Banned), each a list of faces with a
  ⋯ menu per player and a box to add someone, then a World card. Lists come
  from the server's own files when Home Tools can read its folder, else
  from the console where it can tell (the whitelist); every change is a
  console command, so the game itself checks names and saves its files.
  Reloads after each change, every 15 s while visible, and when the server
  starts or stops.
-->
<script lang="ts">
  import { onMount } from 'svelte'
  import { Card } from '@home-tools/ui/components/card'
  import { ToggleSwitch } from '@home-tools/ui/components/toggle-switch'
  import { toast } from '@home-tools/ui/toast'
  import type { Server } from '@/features/servers'
  import {
    getMinecraft,
    playerAction,
    changeWorld,
    PLAYER_NAME,
    type GameMode,
    type McOverview,
    type McPlayer,
    type PlayerAction,
  } from '@/features/minecraft'
  import { PlayerRow } from '@/features/minecraft/player-row'
  import { ReasonDialog } from '@/features/minecraft/reason-dialog'

  // overview is bindable so the page can show the World card elsewhere
  // (WorldControls, beside the players); call load() after it changes.
  let { server, overview = $bindable(null) }: { server: Server; overview?: McOverview | null } = $props()

  type Tab = 'online' | 'whitelist' | 'ops' | 'bans'

    let ov = $derived(overview)
  let failed = $state(false)
  let tab = $state<Tab>('online')
  let working = $state<string | null>(null) // player name (lowercase) or 'whitelist-switch'
  let adding = $state('')
  let reason = $state<ReturnType<typeof ReasonDialog>>()

  let running = $derived(server.state?.running ?? false)
  let live = $derived(running && !!ov?.live)
  let online = $derived(server.players?.names ?? [])

  const key = (n: string) => n.toLowerCase()
  const byName = (list: McPlayer[] | null | undefined) => new Map((list ?? []).map((p) => [key(p.name), p]))
  let ops = $derived(byName(ov?.ops))
  let bans = $derived(byName(ov?.bans))
  let whitelisted = $derived(byName(ov?.whitelist?.players))
  let onlineSet = $derived(new Set(online.map(key)))

  let rows = $derived.by((): string[] => {
    switch (tab) {
      case 'online':
        return online
      case 'whitelist':
        return (ov?.whitelist?.players ?? []).map((p) => p.name)
      case 'ops':
        return (ov?.ops ?? []).map((p) => p.name)
      case 'bans':
        return (ov?.bans ?? []).map((p) => p.name)
    }
  })

  let tabs = $derived([
    { id: 'online' as Tab, label: 'Online', count: online.length as number | null },
    { id: 'whitelist' as Tab, label: 'Whitelist', count: ov?.whitelist ? ov.whitelist.players.length : null },
    { id: 'ops' as Tab, label: 'Operators', count: ov?.ops ? ov.ops.length : null },
    { id: 'bans' as Tab, label: 'Banned', count: ov?.bans ? ov.bans.length : null },
  ])

  const ADD: Partial<Record<Tab, { label: string; action: PlayerAction | 'ban'; button: string }>> = {
    whitelist: { label: 'Add to the whitelist', action: 'whitelist', button: 'Add' },
    ops: { label: 'Make someone an operator', action: 'op', button: 'Make operator' },
    bans: { label: 'Ban a player', action: 'ban', button: 'Ban…' },
  }


  export async function load() {
    try {
      overview = await getMinecraft(server.id)
      failed = false
    } catch (err) {
      console.error('Loading Minecraft lists failed:', err)
      failed = true
    }
  }

  onMount(() => {
    const timer = setInterval(() => document.visibilityState === 'visible' && load(), 15_000)
    return () => clearInterval(timer)
  })

  // On open, and whenever the server starts or stops.
  $effect(() => {
    void running
    load()
  })

  async function act(name: string, action: PlayerAction, extra: { reason?: string; mode?: GameMode } = {}) {
    working = key(name)
    try {
      const { output } = await playerAction(server.id, name, action, extra)
      toast(output || 'Done')
      await load()
      return true
    } catch (err) {
      toast.error((err as Error).message)
      return false
    } finally {
      working = null
    }
  }

  async function add(event: SubmitEvent) {
    event.preventDefault()
    const name = adding.trim()
    const what = ADD[tab]
    if (!what || !PLAYER_NAME.test(name)) return
    if (what.action === 'ban') {
      reason?.open('ban', name)
      return
    }
    if (await act(name, what.action)) adding = ''
  }

  async function kickOrBan(kind: 'kick' | 'ban', name: string, why: string) {
    if ((await act(name, kind, why ? { reason: why } : {})) && kind === 'ban' && key(adding.trim()) === key(name)) adding = ''
  }

  async function setWhitelist(on: boolean) {
    working = 'whitelist-switch'
    try {
      const { output } = await changeWorld(server.id, { whitelist: on })
      toast(output || (on ? 'Whitelist on' : 'Whitelist off'))
      await load()
    } catch (err) {
      toast.error((err as Error).message)
    } finally {
      working = null
    }
  }

  let nameOk = $derived(PLAYER_NAME.test(adding.trim()))
</script>

<Card>
  <section class="players" aria-labelledby="mc-players-title">
    <div class="head">
      <h2 id="mc-players-title">Players</h2>
      {#if !running}<span class="note">Start the server to make changes</span>{/if}
    </div>

    <div class="tabs" role="tablist" aria-label="Player lists">
      {#each tabs as t (t.id)}
        <button
          type="button"
          role="tab"
          id="mc-tab-{t.id}"
          aria-selected={tab === t.id}
          aria-controls="mc-panel"
          tabindex={tab === t.id ? 0 : -1}
          onclick={() => {
            tab = t.id
            adding = ''
          }}
        >
          {t.label}
          {#if t.count !== null}<span class="count">{t.count}</span>{/if}
        </button>
      {/each}
    </div>

    <div id="mc-panel" role="tabpanel" aria-labelledby="mc-tab-{tab}" class="panel">
      {#if tab === 'whitelist' && ov?.whitelist}
        <div class="switch-row">
          <div>
            <p class="switch-label">Only people on the list can join</p>
            <p class="note">
              {#if ov.whitelist.enabled === null}Home Tools can't tell whether it's on right now.{:else if ov.whitelist.enabled}On: anyone else is turned away.{:else}Off: anyone can join.{/if}
            </p>
          </div>
          {#if ov.whitelist.enabled === null}
            <div class="pair">
              <button type="button" class="btn btn-secondary btn-sm" disabled={!live || !!working} onclick={() => setWhitelist(true)}>Turn on</button>
              <button type="button" class="btn btn-quiet btn-sm" disabled={!live || !!working} onclick={() => setWhitelist(false)}>Turn off</button>
            </div>
          {:else}
            <ToggleSwitch
              checked={ov.whitelist.enabled}
              label="Whitelist"
              busy={!live || working === 'whitelist-switch'}
              onchange={setWhitelist}
            />
          {/if}
        </div>
      {/if}

      {#if failed && !ov}
        <p class="note">Couldn't load the lists. <button type="button" class="link" onclick={load}>Try again</button></p>
      {:else if !ov && tab !== 'online'}
        <p class="note">Loading…</p>
      {:else if (tab === 'ops' || tab === 'bans') && ov?.[tab] === null}
        <div class="missing">
          <p>Home Tools can't read this list yet.</p>
          <p class="note">{ov?.files_hint}</p>
        </div>
      {:else if tab === 'whitelist' && !ov?.whitelist}
        <div class="missing">
          <p>{running ? "Couldn't ask the game for its whitelist." : 'The whitelist shows while the server runs.'}</p>
          {#if ov?.files_hint}<p class="note">{ov.files_hint}</p>{/if}
        </div>
      {:else if rows.length === 0}
        <p class="empty">
          {#if tab === 'online'}{running ? "Nobody's online." : "Nobody can be online while it's stopped."}
          {:else if tab === 'whitelist'}Nobody's on the whitelist yet.
          {:else if tab === 'ops'}No operators yet. Operators can use cheats and commands in the game.
          {:else}Nobody's banned. Nice.{/if}
        </p>
      {:else}
        <ul>
          {#each rows as name (name)}
            <PlayerRow
              serverId={server.id}
              {name}
              online={onlineSet.has(key(name))}
              onlineBadge={tab !== 'online'}
              op={ops.get(key(name))}
              whitelisted={whitelisted.has(key(name))}
              ban={bans.get(key(name))}
              live={running && (ov?.live ?? server.console ?? false)}
              busy={working === key(name)}
              onaction={(action, mode) => act(name, action, mode ? { mode } : {})}
              onkick={(kind) => reason?.open(kind, name)}
            />
          {/each}
        </ul>
      {/if}

      {#if ADD[tab] && (tab !== 'whitelist' || ov?.whitelist)}
        <form class="add" onsubmit={add}>
          <label class="visually-hidden" for="mc-add">{ADD[tab]!.label}</label>
          <input
            id="mc-add"
            type="text"
            bind:value={adding}
            placeholder="Minecraft username"
            autocomplete="off"
            autocapitalize="off"
            spellcheck="false"
            maxlength="16"
            disabled={!live}
          />
          <button type="submit" class="btn {tab === 'bans' ? 'btn-secondary' : 'btn-primary'}" disabled={!live || !nameOk || !!working}>
            {ADD[tab]!.button}
          </button>
        </form>
      {/if}
    </div>
  </section>
</Card>

<ReasonDialog bind:this={reason} onconfirm={kickOrBan} />

<style>
  .players {
    display: flex;
    flex-direction: column;
    gap: var(--space-3);
  }

  .head {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    justify-content: space-between;
    gap: var(--space-2);
  }

  h2 {
    font-size: var(--text-md);
  }

  p {
    margin: 0;
  }

  .note {
    color: var(--color-text-muted);
    font-size: var(--text-sm);
  }

  /* Underlined tabs, like the header's (decision #57). */
  .tabs {
    display: flex;
    gap: 0;
    margin: 0 calc(-1 * var(--space-1));
    overflow-x: auto;
    border-bottom: 1px solid var(--color-border);
    scrollbar-width: none;
  }

  .tabs button {
    display: inline-flex;
    flex: none;
    align-items: center;
    gap: var(--space-1);
    min-height: var(--touch-target);
    padding: 0 var(--space-2);
    border: none;
    border-bottom: 2px solid transparent;
    margin-bottom: -1px;
    background: none;
    color: var(--color-text-muted);
    font: inherit;
    font-size: var(--text-sm);
    font-weight: var(--weight-semibold);
    cursor: pointer;
  }

  .tabs button[aria-selected='true'] {
    border-bottom-color: var(--color-accent);
    color: var(--color-text);
  }

  .tabs button:focus-visible {
    outline-offset: -2px;
  }

  .count {
    min-width: 1.25rem;
    padding: 0 0.375rem;
    border-radius: var(--radius-full);
    background: var(--color-surface-sunken);
    font-size: var(--text-xs);
    font-variant-numeric: tabular-nums;
    text-align: center;
  }

  .panel {
    display: flex;
    flex-direction: column;
    gap: var(--space-3);
  }

  .switch-row {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: var(--space-3);
    padding: var(--space-2) var(--space-3);
    border-radius: var(--radius-md);
    background: var(--color-surface-sunken);
  }

  .switch-label {
    font-size: var(--text-sm);
    font-weight: var(--weight-semibold);
  }

  .pair {
    display: flex;
    gap: var(--space-2);
  }

  .missing {
    display: flex;
    flex-direction: column;
    gap: var(--space-1);
    font-size: var(--text-sm);
  }

  .empty {
    padding: var(--space-4) 0;
    color: var(--color-text-muted);
    font-size: var(--text-sm);
    text-align: center;
  }

  ul {
    display: flex;
    flex-direction: column;
    margin: 0;
    padding: 0;
    list-style: none;
  }

  ul :global(li + li) {
    border-top: 1px solid var(--color-border);
  }

  .add {
    display: flex;
    gap: var(--space-2);
  }

  .add input {
    flex: 1;
    min-width: 0;
  }

  .link {
    padding: 0;
    border: none;
    background: none;
    color: var(--color-accent-text);
    font: inherit;
    text-decoration: underline;
    cursor: pointer;
  }
</style>
