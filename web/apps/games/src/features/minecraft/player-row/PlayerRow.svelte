<!--
  One Minecraft player: their face (from Mojang through our server, a plain
  figure when there's none), name, what they are on this server (online,
  operator, whitelisted, banned) and a ⋯ menu with what can be done to
  them. The menu only offers what fits: kick and game mode while they're
  online, unban for banned players. While the game's console can't be
  reached (stopped), the menu is off and says why in its label.
-->
<script lang="ts">
  import { Badge } from '@home-tools/ui/components/badge'
  import { placeUnder } from '@home-tools/ui/menu'
  import { headUrl } from '@/features/servers'
  import { MODES, shortDate, type GameMode, type McPlayer, type PlayerAction } from '@/features/minecraft'

  let {
    serverId,
    name,
    online = false,
    onlineBadge = true,
    op,
    whitelisted = false,
    ban,
    live,
    busy = false,
    onaction,
    onkick,
  }: {
    serverId: string
    name: string
    online?: boolean
    onlineBadge?: boolean // false on the Online tab, where it goes without saying
    op?: McPlayer // their operator entry
    whitelisted?: boolean
    ban?: McPlayer // their ban entry
    live: boolean
    busy?: boolean
    onaction: (action: PlayerAction, mode?: GameMode) => void
    onkick: (kind: 'kick' | 'ban') => void
  } = $props()

  let trigger = $state<HTMLButtonElement>()
  let menu = $state<HTMLDivElement>()
  let failed = $state(false)
  const menuId = `player-${Math.random().toString(36).slice(2, 9)}`

  let detail = $derived.by(() => {
    if (ban) {
      const parts = [ban.reason || 'No reason given']
      if (ban.by && ban.by !== 'Server' && ban.by !== 'Rcon') parts.push(`by ${ban.by}`)
      const when = shortDate(ban.since)
      if (when) parts.push(when)
      return parts.join(' · ')
    }
    return ''
  })

  function choose(action: PlayerAction, mode?: GameMode) {
    menu?.hidePopover()
    onaction(action, mode)
  }

  function kick(kind: 'kick' | 'ban') {
    menu?.hidePopover()
    onkick(kind)
  }
</script>

<li class="row" aria-busy={busy}>
  {#if !failed}
    <img class="head" src={headUrl(serverId, name)} alt="" onerror={() => (failed = true)} />
  {:else}
    <span class="head plain" aria-hidden="true">
      <svg viewBox="0 0 24 24"><circle cx="12" cy="8" r="4" /><path d="M4 21a8 8 0 0 1 16 0" /></svg>
    </span>
  {/if}
  <div class="who">
    <span class="line">
      <span class="name">{name}</span>
      {#if online && onlineBadge}<Badge tone="success" dot>Online</Badge>{/if}
      {#if op}<Badge tone="accent">Operator</Badge>{/if}
      {#if ban}<Badge tone="danger">Banned</Badge>{/if}
    </span>
    {#if detail}<span class="detail">{detail}</span>{/if}
  </div>
  <button
    bind:this={trigger}
    type="button"
    class="btn btn-icon"
    popovertarget={menuId}
    aria-label={live ? `Actions for ${name}` : `Actions for ${name} (start the server first)`}
    disabled={!live || busy}
  >
    <svg viewBox="0 0 24 24"><path d="M5 12h.01 M12 12h.01 M19 12h.01" /></svg>
  </button>
  <div bind:this={menu} id={menuId} class="menu" popover="auto" onbeforetoggle={(e) => placeUnder(e, trigger, menu, 'end')}>
    {#if ban}
      <button type="button" class="menu-item" onclick={() => choose('pardon')}>
        <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M5 12l5 5 9-10" /></svg>
        Unban
      </button>
    {:else}
      {#if op}
        <button type="button" class="menu-item" onclick={() => choose('deop')}>
          <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M3 8l4 4 5-7 5 7 4-4-2 11H5z M4 4l16 16" /></svg>
          Remove operator
        </button>
      {:else}
        <button type="button" class="menu-item" onclick={() => choose('op')}>
          <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M3 8l4 4 5-7 5 7 4-4-2 11H5z" /></svg>
          Make operator
        </button>
      {/if}
      {#if whitelisted}
        <button type="button" class="menu-item" onclick={() => choose('unwhitelist')}>
          <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M5 12h14" /></svg>
          Remove from whitelist
        </button>
      {:else}
        <button type="button" class="menu-item" onclick={() => choose('whitelist')}>
          <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M12 5v14 M5 12h14" /></svg>
          Add to whitelist
        </button>
      {/if}
      {#if online}
        <hr class="menu-separator" />
        <p class="menu-label">Game mode</p>
        {#each MODES as m (m.mode)}
          <button type="button" class="menu-item" onclick={() => choose('gamemode', m.mode)}>{m.label}</button>
        {/each}
        <hr class="menu-separator" />
        <button type="button" class="menu-item" onclick={() => kick('kick')}>
          <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M15 4h4v16h-4 M10 8l-4 4 4 4 M6 12h10" /></svg>
          Kick…
        </button>
      {/if}
      <button type="button" class="menu-item menu-item-danger" onclick={() => kick('ban')}>
        <svg viewBox="0 0 24 24" aria-hidden="true"><circle cx="12" cy="12" r="8" /><path d="M6.5 6.5l11 11" /></svg>
        Ban…
      </button>
    {/if}
  </div>
</li>

<style>
  .row {
    display: flex;
    align-items: center;
    gap: var(--space-3);
    min-height: 3rem;
    padding: var(--space-1) 0;
  }

  .row[aria-busy='true'] {
    opacity: 0.6;
  }

  /* Minecraft faces are 8×8 pixels: scaled up, kept blocky. */
  .head {
    flex: none;
    width: 2rem;
    height: 2rem;
    border-radius: var(--radius-sm);
    image-rendering: pixelated;
  }

  .plain {
    display: grid;
    place-items: center;
    background: var(--color-surface-sunken);
  }

  .plain svg {
    width: 1.1rem;
    height: 1.1rem;
    fill: none;
    stroke: var(--color-text-muted);
    stroke-width: 2;
    stroke-linecap: round;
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

  .detail {
    color: var(--color-text-muted);
    font-size: var(--text-xs);
    overflow-wrap: anywhere;
  }

  .line {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--space-1) var(--space-2);
  }

  .btn-icon svg {
    stroke-width: 3.5;
  }
</style>
