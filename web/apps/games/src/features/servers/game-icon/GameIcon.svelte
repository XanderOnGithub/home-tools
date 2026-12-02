<!--
  A small picture for each game: the icon dropped into data/games/art
  (decision #58) when there is one (`src`), else one drawn here (not the
  games' logos): Minecraft = a block, Valheim = a horned helmet, Terraria
  = a pickaxe, Project Zomboid = a hand out of the ground, 7 Days to Die
  = crossed stakes under a moon, Enshrouded = a flame in a brazier, in the
  person's accent color. Decorative: the game's name is always next to it.
-->
<script lang="ts">
  import type { Game } from '@/features/servers'

  let { game, src = null }: { game: Game; src?: string | null } = $props()
  let failed = $state(false)
</script>

<span class="tile {game}" class:photo={src && !failed} aria-hidden="true">
  {#if src && !failed}
    <img {src} alt="" onerror={() => (failed = true)} />
  {:else}
    <svg viewBox="0 0 48 48">
      {#if game === 'minecraft'}
        <!-- Isometric block: grass top, two dirt sides, a grass lip. -->
        <path class="top" d="M24 6 42 15 24 24 6 15z" />
        <path class="left" d="M6 15 24 24v18L6 33z" />
        <path class="right" d="M42 15 24 24v18l18-9z" />
        <path class="lip" d="M6 15 24 24v5L6 20z M42 15 24 24v5l18-9z" />
      {:else if game === 'terraria'}
        <path class="o3" d="M22 16h4v27a2 2 0 0 1-4 0z" />
        <path class="o1" d="M5 20C12 8 36 8 43 20l-3 2C33 14 15 14 8 22z" />
        <rect class="o2" x="19.5" y="10.5" width="9" height="8" rx="1.5" />
      {:else if game === 'zomboid'}
        <path class="o1" d="M14 34V21a2.5 2.5 0 0 1 5 0v-6a2.5 2.5 0 0 1 5 0v-3a2.5 2.5 0 0 1 5 0v4a2.5 2.5 0 0 1 5 0v18z" />
        <path class="o2" d="M14 26l-4-5a2.5 2.5 0 0 0-4 3l8 10z" />
        <path class="o3" d="M12 34h24v4H12z" />
        <path class="o4" d="M3 44c6-6 36-6 42 0z" />
      {:else if game === '7dtd'}
        <circle class="o4" cx="24" cy="17" r="13" />
        <path class="o1" d="M9 44L31 18l3 3L12 46z M39 44L17 18l-3 3 22 25z" />
        <path class="o2" d="M31 18l3-5 1 6z M17 18l-3-5-1 6z" />
      {:else if game === 'enshrouded'}
        <path class="o1" d="M24 4c-8 9-12 15-12 21a12 12 0 0 0 24 0c0-5-3-9-6-12 0 4-1 7-4 8 1-6 0-11-2-17z" />
        <path class="o3" d="M10 38h28l-4 7H14z" />
      {:else}
        <!-- Helmet: dome, brim, nose guard, two horns. -->
        <path class="horn" d="M12 22c-6-2-8-9-6-14 2 5 6 7 10 8z M36 22c6-2 8-9 6-14-2 5-6 7-10 8z" />
        <path class="dome" d="M11 27c0-9 6-15 13-15s13 6 13 15z" />
        <rect class="brim" x="9" y="26" width="30" height="5" rx="2" />
        <path class="brim" d="M22 31h4v9l-2 2-2-2z" />
      {/if}
    </svg>
  {/if}
</span>

<style>
  .tile {
    display: grid;
    flex: none;
    place-items: center;
    width: 2.75rem;
    height: 2.75rem;
    border-radius: var(--radius-md);
    background: var(--color-surface-sunken);
  }

  .photo {
    overflow: hidden;
  }

  img {
    width: 100%;
    height: 100%;
    object-fit: cover;
  }

  svg {
    width: 1.75rem;
    height: 1.75rem;
  }

  /* One color (the person's accent), shaded with opacity like the rest
   * of the UI: the shape says which game, not the colors. */
  svg {
    color: var(--color-accent);
    fill: currentColor;
  }
  .top,
  .dome,
  .o1 {
    opacity: 1;
  }
  .lip,
  .brim,
  .o2 {
    opacity: 0.8;
  }
  .left,
  .o3 {
    opacity: 0.55;
  }
  .right,
  .horn,
  .o4 {
    opacity: 0.4;
  }
</style>
