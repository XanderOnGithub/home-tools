<!--
  An add-on's icon, through our server (the page may only load from it):
  a Modrinth url, or src for any other of our routes (Thunderstore, Steam).
  Without one, or when it fails: a tile with the first letter.
-->
<script lang="ts">
  import { iconUrl } from '@/features/addons'

  let {
    url,
    src: direct,
    title,
    size = '2.5rem',
    round = false,
  }: { url?: string | null; src?: string | null; title: string; size?: string; round?: boolean } = $props()

  let failed = $state(false)
  let src = $derived(direct ?? iconUrl(url))
</script>

{#if src && !failed}
  <img class="icon" class:round {src} alt="" style:width={size} style:height={size} loading="lazy" onerror={() => (failed = true)} />
{:else}
  <span class="icon letter" class:round aria-hidden="true" style:width={size} style:height={size}>{title.trim().charAt(0).toUpperCase() || '?'}</span>
{/if}

<style>
  .round {
    border-radius: var(--radius-full) !important;
  }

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
