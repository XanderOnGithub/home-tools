<!--
  A server's sections, under its header: Overview (players, world, log),
  Add-ons (Minecraft: plugins or mods, datapacks, resource pack; Valheim:
  mods) and Settings (server.properties; Valheim: the app's settings,
  worlds). Plain links, so each has its own address.
-->
<script lang="ts">
  let {
    id,
    current,
    addons = 'Add-ons',
  }: { id: string; current: 'overview' | 'addons' | 'settings'; addons?: string } = $props()

  let base = $derived(`/servers/${encodeURIComponent(id)}`)
  let tabs = $derived([
    { id: 'overview', label: 'Overview', href: base },
    { id: 'addons', label: addons, href: `${base}/addons` },
    { id: 'settings', label: 'Settings', href: `${base}/settings` },
  ])
</script>

<nav class="tabs" aria-label="Server sections">
  {#each tabs as t (t.id)}
    <a href={t.href} aria-current={current === t.id ? 'page' : undefined}>{t.label}</a>
  {/each}
</nav>

<style>
  .tabs {
    display: flex;
    gap: var(--space-1);
    margin-bottom: var(--space-5);
    overflow-x: auto;
    border-bottom: 1px solid var(--color-border);
    scrollbar-width: none;
  }

  a {
    display: inline-flex;
    flex: none;
    align-items: center;
    min-height: var(--touch-target);
    padding: 0 var(--space-3);
    border-bottom: 2px solid transparent;
    margin-bottom: -1px;
    color: var(--color-text-muted);
    font-size: var(--text-sm);
    font-weight: var(--weight-semibold);
    text-decoration: none;
  }

  a[aria-current='page'] {
    border-bottom-color: var(--color-accent);
    color: var(--color-text);
  }

  @media (hover: hover) {
    a:hover {
      color: var(--color-text);
    }
  }
</style>
