<!--
  New server (decision #66): three steps, then progress. 1 Game: pick
  from the catalog. 2 Settings: the game's form, everyday settings first.
  3 Review: what will be made, after the server has checked it all
  (ZimaOS too, as a dry run), so Create only fails for reasons that
  happen while installing. Then the progress list, polled until done.
  Going back keeps what was typed. When creating is off (ZimaOS not
  connected), the page says why instead of offering a form that can't work.
-->
<script lang="ts">
  import { ApiError } from '@home-tools/ui/api'
  import { Banner } from '@home-tools/ui/components/banner'
  import { Card } from '@home-tools/ui/components/card'
  import { LoadError } from '@home-tools/ui/components/load-error'
  import { PageHeader } from '@home-tools/ui/components/page-header'
  import { Skeleton, SkeletonGroup } from '@home-tools/ui/components/skeleton'
  import {
    checkServer,
    defaults,
    deployServer,
    getCatalog,
    getJob,
    type Catalog,
    type CatalogGame,
    type Job,
    type Review,
  } from '@/features/new-server'
  import { DeployProgress } from '@/features/new-server/deploy-progress'
  import { GamePicker } from '@/features/new-server/game-picker'
  import { SettingsForm } from '@/features/new-server/settings-form'
  import { GameIcon } from '@/features/servers/game-icon'
  import { liveServers } from '@/features/servers/live-servers'
  import { gameArtUrl } from '@/features/servers'

  type Step = 'game' | 'settings' | 'review' | 'progress'

  const live = liveServers()
  let catalog = $state<Catalog | null>(null)
  let loadFailed = $state(false)
  let step = $state<Step>('game')
  let game = $state<CatalogGame | null>(null)
  let values = $state<Record<string, string>>({})
  let review = $state<Review | null>(null)
  let job = $state<Job | null>(null)
  let error = $state<string | null>(null)
  let working = $state(false)

  async function load() {
    loadFailed = false
    try {
      catalog = await getCatalog()
    } catch {
      loadFailed = true
    }
  }
  load()

  function message(e: unknown) {
    return e instanceof ApiError ? e.message : 'Something went wrong.'
  }

  function pick(g: CatalogGame) {
    if (game?.id !== g.id) values = defaults(g)
    game = g
    error = null
    go('settings')
  }

  function go(s: Step) {
    step = s
    scrollTo({ top: 0 })
  }

  async function toReview(event: SubmitEvent) {
    event.preventDefault()
    if (!game || working) return
    working = true
    error = null
    try {
      review = await checkServer({ game: game.id, values })
      go('review')
    } catch (e) {
      error = message(e)
      scrollTo({ top: 0, behavior: matchMedia('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth' })
    } finally {
      working = false
    }
  }

  async function create() {
    if (!game || working) return
    working = true
    error = null
    try {
      job = await deployServer({ game: game.id, values })
      go('progress')
      poll()
    } catch (e) {
      error = message(e)
      scrollTo({ top: 0, behavior: matchMedia('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth' })
    } finally {
      working = false
    }
  }

  // Every 1.5 s until done; a failed poll just tries again (the work goes
  // on on the server either way).
  let timer: ReturnType<typeof setTimeout> | undefined
  async function poll() {
    if (!job || job.done) return
    timer = setTimeout(async () => {
      try {
        job = await getJob(job!.id)
        if (job.done) live.load()
      } catch (e) {
        if (e instanceof ApiError && e.status === 404) {
          job = { ...job!, done: true, error: e.message }
          return
        }
      }
      poll()
    }, 1500)
  }
  $effect(() => () => clearTimeout(timer))

  const STEPS: { id: Step; label: string }[] = [
    { id: 'game', label: 'Game' },
    { id: 'settings', label: 'Settings' },
    { id: 'review', label: 'Review' },
  ]
  let stepIndex = $derived(step === 'progress' ? 3 : STEPS.findIndex((s) => s.id === step))

  let title = $derived(
    step === 'progress' && job
      ? job.done
        ? job.error
          ? `Couldn't create ${job.name}`
          : `${job.name} is ready`
        : `Creating ${job.name}…`
      : 'New server',
  )
  let description = $derived(
    {
      game: 'Pick a game. Home Tools sets it up as a ZimaOS app.',
      settings: `Set up your ${game?.name ?? ''} server. Everything can be changed later.`,
      review: 'Check it over, then create it.',
      progress: job?.done ? undefined : 'You can leave this page; it keeps going.',
    }[step],
  )
  let failedDuringInstall = $derived(job?.done && job.error && job.steps[2]?.state !== 'done')
</script>

{#snippet icon()}<GameIcon game={game!.id} src={game!.art?.includes('icon') ? gameArtUrl(game!.id, 'icon') : null} />{/snippet}

<PageHeader {title} {description} back={{ href: '/', label: 'Servers' }} leading={game && step !== 'game' ? icon : undefined} />

{#if loadFailed}
  <LoadError what="the games" onretry={load} />
{:else if !catalog}
  <SkeletonGroup label="the games">
    <div class="ghosts">
      <Skeleton height="16rem" radius="lg" />
      <Skeleton height="16rem" radius="lg" />
    </div>
  </SkeletonGroup>
{:else if !catalog.ready}
  <Banner tone="warning" title="Creating servers is off">{catalog.reason}</Banner>
{:else}
  {#if step !== 'progress'}
    <ol class="stepper" aria-label="Steps">
      {#each STEPS as s, i (s.id)}
        <li class:current={i === stepIndex} class:past={i < stepIndex} aria-current={i === stepIndex ? 'step' : undefined}>
          {#if i < stepIndex}
            <button type="button" class="step-link" onclick={() => go(s.id)}>
              <span class="num" aria-hidden="true">{i + 1}</span>{s.label}
            </button>
          {:else}
            <span class="num" aria-hidden="true">{i + 1}</span>{s.label}
          {/if}
        </li>
      {/each}
    </ol>
  {/if}

  {#if error}
    <div class="error"><Banner tone="danger" title={error} /></div>
  {/if}

  {#if step === 'game'}
    <GamePicker games={catalog.games} onpick={pick} />
  {:else if step === 'settings' && game}
    <form onsubmit={toReview} novalidate>
      <Card padding="lg">
        <SettingsForm {game} bind:values storage={catalog.storage} />
      </Card>
      <div class="actions">
        <button type="button" class="btn btn-secondary" onclick={() => go('game')}>Back</button>
        <button type="submit" class="btn btn-primary" disabled={working} aria-busy={working}>
          {working ? 'Checking…' : 'Review'}
        </button>
      </div>
    </form>
  {:else if step === 'review' && review && game}
    <Card padding="lg">
      <dl class="review">
        {#each review.rows as row (row.label)}
          <div class="row">
            <dt>{row.label}</dt>
            <dd>{row.value}</dd>
          </div>
        {/each}
      </dl>
    </Card>
    <p class="note">
      It shows up as an app on the ZimaOS dashboard too. The first start downloads the game, which can take a few minutes.
    </p>
    <div class="actions">
      <button type="button" class="btn btn-secondary" onclick={() => go('settings')}>Back</button>
      <button type="button" class="btn btn-primary" onclick={create} disabled={working} aria-busy={working}>
        {working ? 'Starting…' : 'Create server'}
      </button>
    </div>
  {:else if step === 'progress' && job}
    <Card padding="lg">
      <DeployProgress {job} />
    </Card>
    {#if job.done}
      <div class="actions">
        {#if failedDuringInstall}
          <button type="button" class="btn btn-secondary" onclick={() => go('settings')}>Back to settings</button>
        {:else}
          <a class="btn btn-secondary" href="/">All servers</a>
          <a class="btn btn-primary" href="/servers/{encodeURIComponent(job.server_id)}">Open {job.name}</a>
        {/if}
      </div>
    {/if}
  {/if}
{/if}

<style>
  .ghosts {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(min(15rem, 100%), 1fr));
    gap: var(--space-4);
  }

  .stepper {
    display: flex;
    gap: var(--space-2) var(--space-5);
    flex-wrap: wrap;
    margin: 0 0 var(--space-6);
    padding: 0;
    list-style: none;
    color: var(--color-text-muted);
    font-size: var(--text-sm);
    font-weight: var(--weight-medium);
  }

  .stepper li,
  .step-link {
    display: flex;
    align-items: center;
    gap: var(--space-2);
  }

  .step-link {
    min-height: var(--touch-target);
    padding: 0;
    border: none;
    background: none;
    color: inherit;
    font: inherit;
    cursor: pointer;
  }

  .step-link:hover {
    color: var(--color-text);
  }

  .num {
    display: grid;
    place-items: center;
    width: 1.6rem;
    height: 1.6rem;
    border: 2px solid var(--color-border-strong);
    border-radius: 50%;
    font-size: var(--text-xs);
    font-weight: var(--weight-bold);
  }

  .stepper .current {
    color: var(--color-text);
    font-weight: var(--weight-semibold);
  }

  .current .num,
  .past .num {
    border-color: var(--color-accent);
    background: var(--color-accent);
    color: var(--color-on-accent);
  }

  .error {
    margin-bottom: var(--space-4);
  }

  .actions {
    display: flex;
    justify-content: flex-end;
    flex-wrap: wrap;
    gap: var(--space-3);
    margin-top: var(--space-5);
  }

  .review {
    display: grid;
    margin: 0;
  }

  .row {
    display: grid;
    grid-template-columns: minmax(8rem, 12rem) 1fr;
    gap: var(--space-4);
    padding: var(--space-3) 0;
    border-bottom: 1px solid var(--color-border);
  }

  .row:first-child {
    padding-top: 0;
  }

  .row:last-child {
    padding-bottom: 0;
    border-bottom: none;
  }

  dt {
    color: var(--color-text-muted);
  }

  dd {
    margin: 0;
    font-weight: var(--weight-medium);
    overflow-wrap: anywhere;
  }

  .note {
    margin: var(--space-4) 0 0;
    color: var(--color-text-muted);
    font-size: var(--text-sm);
  }

  @media (max-width: 30rem) {
    .row {
      grid-template-columns: 1fr;
      gap: var(--space-1);
    }
  }
</style>
