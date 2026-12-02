<!--
  Step 1 of New server: the game catalog. A search box (matches the name,
  the line under it and the adapter's keywords, so "paper" or "xbox"
  finds the right game) over one tall card per game, drawn like the
  server covers on the home page. Picking one goes straight to step 2.
-->
<script lang="ts">
  import type { CatalogGame } from '@/features/new-server'
  import { GameCover } from '@/features/servers/game-cover'
  import { gameArtUrl } from '@/features/servers'

  let { games, onpick }: { games: CatalogGame[]; onpick: (g: CatalogGame) => void } = $props()

  let query = $state('')
  let shown = $derived.by(() => {
    const q = query.trim().toLowerCase()
    if (!q) return games
    return games.filter((g) => [g.name, g.tagline, ...(g.keywords ?? [])].some((s) => s.toLowerCase().includes(q)))
  })

  /** The catalog's picture: the game's banner (3:2), else its cover (cropped), else the drawing. */
  function catalogArt(game: CatalogGame): string | null {
    if (game.art?.includes('banner')) return gameArtUrl(game.id, 'banner')
    if (game.art?.includes('cover')) return gameArtUrl(game.id, 'cover')
    return null
  }
</script>

<div class="picker">
  {#if games.length > 4}
    <input type="search" placeholder="Search games" aria-label="Search games" bind:value={query} />
  {/if}
  {#if shown.length === 0}
    <p class="none">No game matches “{query}”.</p>
  {:else}
    <ul class="grid">
      {#each shown as game (game.id)}
        <li>
          <button type="button" class="game pressable" onclick={() => onpick(game)}>
            <span class="art"><GameCover game={game.id} src={catalogArt(game)} /></span>
            <span class="text">
              <span class="name">{game.name}</span>
              <span class="tagline">{game.tagline}</span>
            </span>
          </button>
        </li>
      {/each}
    </ul>
  {/if}
</div>

<style>
  .picker {
    display: flex;
    flex-direction: column;
    gap: var(--space-4);
  }

  input[type='search'] {
    max-width: 24rem;
  }

  .grid {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(min(15rem, 100%), 1fr));
    gap: var(--space-4);
    margin: 0;
    padding: 0;
    list-style: none;
  }

  .game {
    display: flex;
    flex-direction: column;
    width: 100%;
    height: 100%;
    padding: 0;
    overflow: hidden;
    border: 1px solid var(--color-border);
    border-radius: var(--radius-lg);
    background: var(--color-surface);
    color: inherit;
    font: inherit;
    text-align: left;
    cursor: pointer;
  }

  .game:focus-visible {
    outline: 2px solid var(--color-accent);
    outline-offset: 2px;
  }

  /* A wide crop of the cover: the catalog is about choosing, not browsing. */
  .art {
    display: block;
    aspect-ratio: 3 / 2;
    overflow: hidden;
  }

  .art :global(> *) {
    width: 100%;
    height: 100%;
  }

  .text {
    display: flex;
    flex-direction: column;
    gap: var(--space-1);
    padding: var(--space-4);
  }

  .name {
    font-size: var(--text-lg);
    font-weight: var(--weight-bold);
  }

  .tagline,
  .none {
    color: var(--color-text-muted);
    font-size: var(--text-sm);
  }

  .none {
    margin: 0;
  }
</style>
