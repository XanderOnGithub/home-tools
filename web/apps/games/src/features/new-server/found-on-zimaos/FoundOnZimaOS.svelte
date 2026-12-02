<!--
  Game servers ZimaOS runs that Home Tools doesn't know yet (decision #66,
  discovery). Only listed: nothing is changed or added. Adding them here
  without reinstalling is phase 2 (adoption); until then the line says
  how. Hidden when there are none or ZimaOS isn't connected.
-->
<script lang="ts">
  import { Card } from '@home-tools/ui/components/card'
  import { getDiscovered, type Discovered } from '@/features/new-server'
  import { GAMES, gameArtUrl } from '@/features/servers'
  import { GameIcon } from '@/features/servers/game-icon'

  let found = $state<Discovered[]>([])
  getDiscovered()
    .then((d) => (found = d))
    .catch(() => {}) // a quiet extra: no error state of its own
</script>

{#if found.length}
  <section class="found" aria-labelledby="found-title">
    <h2 id="found-title">Also on ZimaOS</h2>
    <p class="lead">Game servers Home Tools doesn't manage yet. Adding them without reinstalling is coming next.</p>
    <Card padding="none">
      <ul>
        {#each found as app (app.app)}
          <li>
            <GameIcon game={app.game} src={gameArtUrl(app.game, 'icon')} />
            <span class="text">
              <span class="name">{app.title}</span>
              <span class="meta">{GAMES[app.game]} · {app.status === 'running' ? 'Running' : 'Not running'} · {app.image}</span>
            </span>
          </li>
        {/each}
      </ul>
    </Card>
  </section>
{/if}

<style>
  .found {
    margin-top: var(--space-7);
  }

  h2 {
    margin: 0 0 var(--space-1);
  }

  .lead {
    margin: 0 0 var(--space-4);
    color: var(--color-text-muted);
    font-size: var(--text-sm);
  }

  ul {
    margin: 0;
    padding: 0;
    list-style: none;
  }

  li {
    display: flex;
    align-items: center;
    gap: var(--space-3);
    padding: var(--space-3) var(--space-4);
  }

  li + li {
    border-top: 1px solid var(--color-border);
  }

  .text {
    display: flex;
    flex-direction: column;
    min-width: 0;
  }

  .name {
    font-weight: var(--weight-semibold);
  }

  .meta {
    overflow: hidden;
    color: var(--color-text-muted);
    font-size: var(--text-sm);
    text-overflow: ellipsis;
    white-space: nowrap;
  }
</style>
