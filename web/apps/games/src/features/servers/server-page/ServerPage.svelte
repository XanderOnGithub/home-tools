<!--
  One server, laid out like a dashboard: the header (icon, name, status,
  ⋯ menu with Rename), then the live log and console as the main column,
  with who's online and who joined and left beside it (stacked on phones,
  players first). Minecraft with RCON gets the Players card (lists and
  actions, #69) above the log and the World card beside it. After an action the log reconnects, since a stop or restart
  ends the stream.
-->
<script lang="ts">
  import { Card } from '@home-tools/ui/components/card'
  import { EmptyState } from '@home-tools/ui/components/empty-state'
  import { LoadError } from '@home-tools/ui/components/load-error'
  import { PageHeader } from '@home-tools/ui/components/page-header'
  import { Skeleton, SkeletonGroup } from '@home-tools/ui/components/skeleton'
  import { GAMES, artUrl, details, type Action, type Server } from '@/features/servers'
  import { ActivityList } from '@/features/servers/activity-list'
  import { ConsoleView } from '@/features/servers/console-view'
  import { GameIcon } from '@/features/servers/game-icon'
  import { liveServers } from '@/features/servers/live-servers'
  import { LogView } from '@/features/servers/log-view'
  import { PlayerList } from '@/features/servers/player-list'
  import { ServerMenu } from '@/features/servers/server-menu'
  import { ServerStatus } from '@/features/servers/server-status'
  import { RemoveServer } from '@/features/new-server/remove-server'
  import { MinecraftControl } from '@/features/minecraft/minecraft-control'
  import { WorldControls } from '@/features/minecraft/world-controls'
  import type { McOverview } from '@/features/minecraft'
  import { ServerTabs } from '@/features/addons/server-tabs'
  import { AddonsPage } from '@/features/addons/addons-page'
  import { SettingsPage } from '@/features/addons/settings-page'
  import { ValheimPlayers } from '@/features/valheim/valheim-players'
  import { ModsPage } from '@/features/valheim/mods-page'
  import { ValheimSettings } from '@/features/valheim/valheim-settings'
  import { RenameDialog } from '@/features/servers/rename-dialog'

  let { id, section = 'overview' }: { id: string; section?: 'overview' | 'addons' | 'settings' } = $props()

  const live = liveServers()
  let server = $derived(live.servers.find((s) => s.id === id))
  let pending = $state<Action | null>(null)
  let logKey = $state(0)
  let rename = $state<ReturnType<typeof RenameDialog>>()
  let mc = $state<ReturnType<typeof MinecraftControl>>()
  let overview = $state<McOverview | null>(null)
  // Minecraft with RCON gets the full player and world controls (#69).
  let control = $derived(server?.game === 'minecraft' && !!server.console)

  let subtitle = $derived.by(() => {
    if (!server) return undefined
    const parts: string[] = []
    if (GAMES[server.game] !== server.name) parts.push(GAMES[server.game])
    if (server.version && server.version !== 'LATEST') parts.push(server.version)
    if (!pending && details(server)) parts.push(details(server))
    return parts.join(' · ') || undefined
  })

  function changed(s: Server) {
    live.update(s)
    logKey++ // a fresh stream for the new run
  }

  const BACK = { href: '/', label: 'Servers' }
</script>

{#if live.status === 'error'}
  <PageHeader title="Server" back={BACK} />
  <LoadError what="the server" onretry={live.load} />
{:else if live.status === 'loading'}
  <SkeletonGroup label="the server">
    <div class="ghost-head">
      <Skeleton width="4rem" height="0.9rem" />
      <Skeleton width="14rem" height="1.75rem" />
      <Skeleton width="10rem" height="0.9rem" />
    </div>
    <div class="layout">
      <div class="side"><Skeleton height="10rem" radius="lg" /></div>
      <div class="main"><Skeleton height="24rem" radius="lg" /></div>
    </div>
  </SkeletonGroup>
{:else if !server}
  <PageHeader title="Server not found" back={BACK} />
  <EmptyState title="No server called “{id}”" description="It may have been renamed or removed from the data folder.">
    {#snippet action()}<a class="btn btn-secondary" href="/">All servers</a>{/snippet}
  </EmptyState>
{:else}
  <PageHeader title={server.name} description={subtitle} back={BACK}>
    {#snippet leading()}<GameIcon game={server!.game} src={artUrl(server!, 'icon')} />{/snippet}
    {#snippet meta()}<ServerStatus server={server!} {pending} />{/snippet}
    {#snippet actions()}<ServerMenu server={server!} bind:pending onchange={changed} onrename={() => rename?.open()} />{/snippet}
  </PageHeader>

  {#if server.game === 'minecraft'}<ServerTabs {id} current={section} />{/if}
  {#if server.game === 'valheim'}<ServerTabs {id} current={section} addons="Mods" />{/if}

  {#if server.game === 'minecraft' && section === 'addons'}
    <AddonsPage {server} />
  {:else if server.game === 'minecraft' && section === 'settings'}
    <SettingsPage {server} />
  {:else if server.game === 'valheim' && section === 'addons'}
    <ModsPage {server} />
  {:else if server.game === 'valheim' && section === 'settings'}
    <ValheimSettings {server} />
  {:else}
  <div class="layout">
    <div class="side">
      {#if server.address}
        <div class="join-slot">
          <Card>
            <p class="join-label">Join at</p>
            <p class="join"><code>{server.address}</code></p>
          </Card>
        </div>
      {/if}
      {#if !control}<Card><PlayerList {server} /></Card>{/if}
      {#if control && server.state?.running && overview?.live && overview.world}
        <div class="world-slot"><Card><WorldControls serverId={server.id} world={overview.world} onchanged={() => mc?.load()} /></Card></div>
      {/if}
      {#if server.state}<Card><ActivityList {server} /></Card>{/if}
    </div>
    <div class="main">
      {#if control}<div class="players-slot"><MinecraftControl bind:this={mc} bind:overview {server} /></div>{/if}
      {#if server.game === 'valheim'}<div class="players-slot"><ValheimPlayers {server} /></div>{/if}
      {#if server.state}
        <Card padding="none">
          {#key logKey}
            <LogView {id} />
          {/key}
          {#if server.console && server.state.running}<ConsoleView {id} />{/if}
        </Card>
      {/if}
    </div>
  </div>
  {#if server.managed}<RemoveServer {server} />{/if}
  {/if}
  <RenameDialog bind:this={rename} {server} onrenamed={(s) => live.update({ ...server!, name: s.name })} />
{/if}

<style>
  .join-label {
    margin: 0 0 var(--space-1);
    color: var(--color-text-muted);
    font-size: var(--text-sm);
  }

  .join {
    margin: 0;
    font-size: var(--text-lg);
    font-weight: var(--weight-semibold);
    overflow-wrap: anywhere;
  }

  .ghost-head {
    display: flex;
    flex-direction: column;
    gap: var(--space-3);
    margin-bottom: var(--space-6);
  }

  .layout {
    display: grid;
    gap: var(--space-4);
    align-items: start;
  }

  .side,
  .main,
  .players-slot {
    display: flex;
    flex-direction: column;
    gap: var(--space-4);
    min-width: 0;
  }

  @media (min-width: 56rem) {
    .layout {
      grid-template-columns: 20rem 1fr;
    }
  }

  /* Phones: one column, with Minecraft's players right under "Join at"
     and the world settings after them (they live in different columns on
     wide screens). */
  @media (max-width: 55.99rem) {
    .layout {
      display: flex;
      flex-direction: column;
      align-items: stretch;
    }

    .side,
    .main {
      display: contents;
    }

    .join-slot,
    .players-slot,
    .world-slot {
      display: flex;
      flex-direction: column;
      gap: var(--space-4);
      min-width: 0;
    }

    .join-slot {
      order: -2;
    }

    .players-slot {
      order: -1;
    }
  }
</style>
