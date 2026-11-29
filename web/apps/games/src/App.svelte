<!--
  Games: pick a profile (shared with every tool, ADR 0007; the choice is
  remembered across subdomains), then the shared app shell (same header,
  nav and spacing as fitness) around the server list ("/") or one server's
  page ("/servers/<id>", plus "/addons" and "/settings" for Minecraft). The profile gives the accent color; who may do
  what is a later decision.
-->
<script lang="ts">
  import { AppShell } from '@home-tools/ui/app-shell'
  import { ProfilePicker } from '@home-tools/ui/profiles/profile-picker'
  import { forgetProfile } from '@home-tools/ui/profiles/remembered'
  import type { Profile } from '@home-tools/ui/profiles/types'
  import { router } from '@home-tools/ui/router'
  import { ServerList } from '@/features/servers/server-list'
  import { ServerPage } from '@/features/servers/server-page'
  import { NewServerPage } from '@/features/new-server/new-server-page'
  import { NotFound } from '@/features/shell/not-found'

  const LINKS = [
    // A rack server: two stacked units with status lights.
    { href: '/', label: 'Servers', icon: 'M4 4h16v7H4z M4 13h16v7H4z M8 7.5h.01 M8 16.5h.01' },
  ]

  let profile = $state<Profile | null>(null)

  let serverMatch = $derived(router.path.match(/^\/servers\/([^/]+)(?:\/(addons|settings))?$/))
  let serverId = $derived(serverMatch?.[1] ?? null)
  let section = $derived((serverMatch?.[2] ?? 'overview') as 'overview' | 'addons' | 'settings')

  $effect(() => {
    if (profile) document.documentElement.dataset.accent = profile.color
    else delete document.documentElement.dataset.accent
  })

  $effect(() => {
    document.title = serverId
      ? `${decodeURIComponent(serverId)} · Games`
      : router.path === '/new'
        ? 'New server · Games'
        : 'Games · Home Tools'
  })

  function switchProfile() {
    forgetProfile()
    profile = null
  }
</script>

{#if !profile}
  <main>
    <ProfilePicker onselect={(p) => (profile = p)} title="Who's playing?" />
  </main>
{:else}
  <AppShell tool="games" links={LINKS} {profile} onswitch={switchProfile}>
    {#if router.path === '/'}
      <ServerList />
    {:else if router.path === '/new'}
      <NewServerPage />
    {:else if serverId}
      {#key serverId}
        <ServerPage id={decodeURIComponent(serverId)} {section} />
      {/key}
    {:else}
      <NotFound />
    {/if}
  </AppShell>
{/if}
