<!--
  The bot's slash commands: what each does, who may use it, and whether
  it's on (a command whose feature is off is gone from Discord).
-->
<script lang="ts">
  import { Badge } from '@home-tools/ui/components/badge'
  import { Card } from '@home-tools/ui/components/card'
  import type { Features } from '@/features/bot'

  let { features }: { features: Features } = $props()

  let commands = $derived([
    { name: '/status', what: 'Check public service notices and game activity. Get a DM when an issue clears.', who: 'Anyone', on: true },
    { name: '/avatar', what: 'Open a profile or server avatar privately', who: 'Anyone', on: true },
    { name: '/teams', what: 'Pick 2–20 people and reshuffle two sides before sharing', who: 'Anyone', on: true },
    { name: 'Quote', what: 'Select Apps → Quote on a message to preview it with a source link', who: 'Anyone', on: true },
    { name: '/sens', what: 'Pick two games, preview your sensitivity privately and share the result', who: 'Anyone', on: true },
    { name: '/start', what: 'Starts a game server', who: 'Verified', on: true },
    { name: '/stop', what: 'Stops a game server (it saves first)', who: 'Verified', on: true },
    { name: '/restart', what: 'Restart a server. All three power commands share a 2-minute cooldown per server', who: 'Verified', on: true },
    { name: '/whitelist', what: 'Add or remove players publicly, or view the list privately', who: 'Verified', on: true },
    { name: '/blob', what: 'Pick a color, preview a still or animated blob and share it when ready', who: 'Anyone', on: features.blob.enabled },
  ])
</script>

<Card padding="none">
  <ul class="card-list">
    {#each commands as c (c.name)}
      <li class:off={!c.on}>
        <code>{c.name}</code>
        <span class="what">{c.what}</span>
        <span class="badges">
          {#if c.on}
            <Badge tone={c.who === 'Verified' ? 'accent' : 'neutral'}>{c.who}</Badge>
          {:else}
            <Badge>Off</Badge>
          {/if}
        </span>
      </li>
    {/each}
  </ul>
</Card>

<style>
  /* Stacks by the list's own width, so it fits a side column too. */
  ul {
    container-type: inline-size;
  }

  li {
    display: grid;
    grid-template-columns: 6.5rem 1fr auto;
    align-items: center;
    gap: var(--space-1) var(--space-4);
    padding: var(--space-3) var(--space-4);
    font-size: var(--text-sm);
  }

  @container (max-width: 32rem) {
    li {
      grid-template-columns: 1fr auto;
      grid-template-areas: 'name badges' 'what what';
    }

    code {
      grid-area: name;
    }

    .what {
      grid-area: what;
    }

    .badges {
      grid-area: badges;
    }
  }

  code {
    font-family: var(--font-mono);
    font-weight: var(--weight-semibold);
  }

  .what {
    color: var(--color-text-muted);
  }

  .off code,
  .off .what {
    opacity: 0.55;
  }
</style>
