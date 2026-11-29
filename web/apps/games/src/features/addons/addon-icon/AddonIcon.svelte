<!--
  A Modrinth project's icon, through our server (the page may only load
  from it). Without one, or when it fails: a tile with the first letter.
-->
<script lang="ts">
  import { iconUrl } from '@/features/addons'

  let { url, title, size = '2.5rem' }: { url?: string | null; title: string; size?: string } = $props()

  let failed = $state(false)
  let src = $derived(iconUrl(url))
</script>

{#if src && !failed}
  <img class="icon" {src} alt="" style:width={size} style:height={size} loading="lazy" onerror={() => (failed = true)} />
{:else}
  <span class="icon letter" aria-hidden="true" style:width={size} style:height={size}>{title.trim().charAt(0).toUpperCase() || '?'}</span>
{/if}

<style>
  .icon {
    flex: none;
    border-radius: var(--radius-md);
    object-fit: cover;
    background: var(--color-surface-sunken);
  }

  .letter {
    display: grid;
    place-items: center;
    color: var(--color-accent-text);
    background: var(--color-accent-subtle);
    font-weight: var(--weight-bold);
  }
</style>
