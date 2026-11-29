<!--
  Server files that didn't load at startup (a stray comma typed by hand):
  those servers are left out instead of keeping Home Tools from starting,
  and this says which files to fix. Shows nothing when all loaded.
-->
<script lang="ts">
  import { onMount } from 'svelte'
  import { Banner } from '@home-tools/ui/components/banner'
  import { getBrokenServers, type BrokenServer } from '@/features/servers'

  let broken = $state<BrokenServer[]>([])

  onMount(async () => {
    try {
      broken = await getBrokenServers()
    } catch {
      // an older server without the route, or offline: nothing to say
    }
  })
</script>

{#if broken.length}
  <div class="banner">
    <Banner tone="warning" title={broken.length === 1 ? 'A server file didn’t load' : `${broken.length} server files didn’t load`}>
      Fix {broken.length === 1 ? 'it' : 'them'} in the data folder’s games/servers, then restart Home Tools.
    </Banner>
    <ul>
      {#each broken as b (b.file)}
        <li><code>{b.file}</code> <span>{b.error}</span></li>
      {/each}
    </ul>
  </div>
{/if}

<style>
  .banner {
    display: flex;
    flex-direction: column;
    gap: var(--space-2);
    margin-bottom: var(--space-6);
  }

  ul {
    display: flex;
    flex-direction: column;
    gap: var(--space-1);
    margin: 0;
    padding: 0 var(--space-4);
    list-style: none;
    font-size: var(--text-sm);
  }

  li {
    overflow-wrap: anywhere;
  }

  span {
    color: var(--color-text-muted);
  }
</style>
