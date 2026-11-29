<!--
  The world's quick settings, each one tap: the time of day (a sky strip
  shows where the sun is now), weather, difficulty, the game rules people
  actually change (keep inventory, PvP, mob griefing…) and "Save now".
  Each change is one RCON command; the game's answer comes back as a
  toast. Only rules this server's version answers to are listed.
-->
<script lang="ts">
  import { ToggleSwitch } from '@home-tools/ui/components/toggle-switch'
  import { toast } from '@home-tools/ui/toast'
  import { changeWorld, partOfDay, type Difficulty, type McWorld, type WorldChange } from '@/features/minecraft'

  let { serverId, world, onchanged }: { serverId: string; world: McWorld; onchanged: () => void } = $props()

  let busy = $state<string | null>(null) // which control is saving

  const TIMES = [
    { time: 'day', label: 'Morning', icon: 'sun' },
    { time: 'noon', label: 'Noon', icon: 'sun' },
    { time: 'night', label: 'Night', icon: 'moon' },
    { time: 'midnight', label: 'Midnight', icon: 'moon' },
  ] as const
  const WEATHER = [
    { weather: 'clear', label: 'Clear' },
    { weather: 'rain', label: 'Rain' },
    { weather: 'thunder', label: 'Storm' },
  ] as const
  const DIFFICULTIES: { value: Difficulty; label: string }[] = [
    { value: 'peaceful', label: 'Peaceful' },
    { value: 'easy', label: 'Easy' },
    { value: 'normal', label: 'Normal' },
    { value: 'hard', label: 'Hard' },
  ]

  // 0 ticks = 6 am; the strip starts at sunrise like the game's day.
  let sun = $derived(world.time >= 0 ? (world.time / 24000) * 100 : null)
  let night = $derived(world.time >= 13000 && world.time < 23000)

  async function change(key: string, c: WorldChange, done: string) {
    busy = key
    try {
      const { output } = await changeWorld(serverId, c)
      toast(output || done)
      onchanged()
    } catch (err) {
      toast.error((err as Error).message)
    } finally {
      busy = null
    }
  }

  function setNumber(key: string, label: string, input: HTMLInputElement, current: string) {
    const v = input.valueAsNumber
    if (!Number.isInteger(v) || v < 0 || v > 100 || String(v) === current) {
      input.value = current
      return
    }
    change(key, { rule: { key, value: String(v) } }, `${label}: ${v}`)
  }
</script>

<section class="world" aria-labelledby="world-title">
  <h2 id="world-title">World</h2>

  <div class="group">
    <div class="group-head">
      <h3>Time</h3>
      {#if sun !== null}<span class="now">{partOfDay(world.time)}</span>{/if}
    </div>
    {#if sun !== null}
      <div class="sky" aria-hidden="true">
        <span class="body" class:moon={night} style:left="{sun}%"></span>
      </div>
    {/if}
    <div class="buttons four">
      {#each TIMES as t (t.time)}
        <button
          type="button"
          class="btn btn-secondary btn-sm"
          disabled={!!busy}
          aria-busy={busy === `time-${t.time}`}
          onclick={() => change(`time-${t.time}`, { time: t.time }, `Time set to ${t.label.toLowerCase()}`)}
        >
          {#if t.icon === 'sun'}
            <svg viewBox="0 0 24 24" aria-hidden="true"><circle cx="12" cy="12" r="4" /><path d="M12 2v2 M12 20v2 M2 12h2 M20 12h2 M5 5l1.5 1.5 M17.5 17.5L19 19 M5 19l1.5-1.5 M17.5 6.5L19 5" /></svg>
          {:else}
            <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M20 14.5A8 8 0 0 1 9.5 4a8 8 0 1 0 10.5 10.5z" /></svg>
          {/if}
          {t.label}
        </button>
      {/each}
    </div>
  </div>

  <div class="group">
    <h3>Weather</h3>
    <div class="buttons three">
      {#each WEATHER as w (w.weather)}
        <button
          type="button"
          class="btn btn-secondary btn-sm"
          disabled={!!busy}
          aria-busy={busy === `weather-${w.weather}`}
          onclick={() => change(`weather-${w.weather}`, { weather: w.weather }, `Weather: ${w.label.toLowerCase()}`)}
        >
          {#if w.weather === 'clear'}
            <svg viewBox="0 0 24 24" aria-hidden="true"><circle cx="12" cy="12" r="4" /><path d="M12 3v1 M12 20v1 M3 12h1 M20 12h1" /></svg>
          {:else if w.weather === 'rain'}
            <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M7 15a4 4 0 1 1 1-7.9A5 5 0 0 1 18 9a3 3 0 0 1 0 6z M9 18l-1 2 M13 18l-1 2 M17 18l-1 2" /></svg>
          {:else}
            <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M7 15a4 4 0 1 1 1-7.9A5 5 0 0 1 18 9a3 3 0 0 1 0 6z M13 13l-2 4h3l-2 4" /></svg>
          {/if}
          {w.label}
        </button>
      {/each}
    </div>
  </div>

  {#if world.difficulty}
    <fieldset class="group">
      <legend><h3>Difficulty</h3></legend>
      <div class="segmented">
        {#each DIFFICULTIES as d (d.value)}
          <label>
            <input
              type="radio"
              name="difficulty-{serverId}"
              value={d.value}
              checked={world.difficulty === d.value}
              disabled={!!busy}
              onchange={() => change('difficulty', { difficulty: d.value }, `Difficulty: ${d.label}`)}
            />{d.label}
          </label>
        {/each}
      </div>
    </fieldset>
  {/if}

  {#if world.rules.length}
    <div class="group">
      <h3>Rules</h3>
      <ul class="rules">
        {#each world.rules as r (r.key)}
          <li>
            <span>{r.label}</span>
            {#if r.kind === 'bool'}
              <ToggleSwitch
                checked={r.value === 'true'}
                label={r.label}
                busy={busy === r.key}
                onchange={(on) => change(r.key, { rule: { key: r.key, value: String(on) } }, `${r.label}: ${on ? 'on' : 'off'}`)}
              />
            {:else}
              <input
                type="number"
                min="0"
                max="100"
                inputmode="numeric"
                aria-label={r.label}
                value={r.value}
                disabled={busy === r.key}
                onchange={(e) => setNumber(r.key, r.label, e.currentTarget, r.value)}
              />
            {/if}
          </li>
        {/each}
      </ul>
    </div>
  {/if}

  <button
    type="button"
    class="btn btn-secondary save"
    disabled={!!busy}
    aria-busy={busy === 'save'}
    onclick={() => change('save', { save: true }, 'World saved')}
  >
    <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M5 4h11l3 3v13H5z M8 4v5h8V4 M8 20v-6h8v6" /></svg>
    {busy === 'save' ? 'Saving…' : 'Save the world now'}
  </button>
</section>

<style>
  .world {
    container-type: inline-size;
    display: flex;
    width: 100%;
    flex-direction: column;
    gap: var(--space-5);
  }

  h2 {
    font-size: var(--text-md);
  }

  h3 {
    font-size: var(--text-sm);
    font-weight: var(--weight-semibold);
  }

  .group {
    display: flex;
    flex-direction: column;
    gap: var(--space-2);
    min-width: 0;
    margin: 0;
    padding: 0;
    border: none;
  }

  legend {
    padding: 0;
    margin-bottom: var(--space-2);
  }

  .group-head {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
  }

  .now {
    color: var(--color-text-muted);
    font-size: var(--text-sm);
  }

  /* One Minecraft day from sunrise: morning, noon, sunset, night, sunrise. */
  .sky {
    position: relative;
    height: 0.75rem;
    margin: var(--space-2) 0.625rem;
    border-radius: var(--radius-pill);
    background: linear-gradient(
      90deg,
      #fcd9a0 0%,
      #9fd8ff 12%,
      #6ec6ff 30%,
      #9fd8ff 46%,
      #f5a25d 52%,
      #3b3f8f 56%,
      #141836 75%,
      #3b3f8f 92%,
      #fcd9a0 100%
    );
  }

  .body {
    position: absolute;
    top: 50%;
    width: 1.25rem;
    height: 1.25rem;
    translate: -50% -50%;
    border: 2px solid var(--color-surface);
    border-radius: 50%;
    background: #fde047;
    box-shadow: 0 0 0 3px rgb(253 224 71 / 0.35);
    transition: left var(--duration-slow, 400ms) var(--ease-out);
  }

  .body.moon {
    background: #e5e7eb;
    box-shadow: 0 0 0 3px rgb(229 231 235 / 0.3);
  }

  .buttons {
    display: grid;
    gap: var(--space-2);
  }

  .buttons.four {
    grid-template-columns: repeat(2, 1fr);
  }

  .buttons.three {
    grid-template-columns: repeat(3, 1fr);
  }

  @container (min-width: 28rem) {
    .buttons.four {
      grid-template-columns: repeat(4, 1fr);
    }
  }

  .buttons svg,
  .save svg {
    width: 1rem;
    height: 1rem;
    fill: none;
    stroke: currentColor;
    stroke-width: 2;
    stroke-linecap: round;
    stroke-linejoin: round;
  }

  .segmented {
    display: grid;
    grid-template-columns: repeat(4, 1fr);
    gap: 0.125rem;
    padding: 0.1875rem;
    border-radius: var(--radius-md);
    background: var(--color-surface-sunken);
  }

  .segmented label {
    display: grid;
    place-items: center;
    min-height: 2.5rem;
    border-radius: calc(var(--radius-md) - 0.125rem);
    color: var(--color-text-muted);
    font-size: var(--text-sm);
    font-weight: var(--weight-semibold);
    cursor: pointer;
  }

  .segmented input {
    position: absolute;
    opacity: 0;
    pointer-events: none;
  }

  .segmented label:has(:checked) {
    background: var(--color-surface);
    color: var(--color-text);
    box-shadow: var(--shadow-sm);
  }

  .segmented label:has(:focus-visible) {
    outline: var(--focus-ring);
    outline-offset: -2px;
  }

  .rules {
    display: flex;
    flex-direction: column;
    margin: 0;
    padding: 0;
    list-style: none;
  }

  .rules li {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: var(--space-3);
    min-height: var(--touch-target);
    font-size: var(--text-sm);
  }

  .rules li + li {
    border-top: 1px solid var(--color-border);
  }

  .rules input {
    width: 5rem;
    text-align: right;
  }

  .save {
    align-self: flex-start;
  }
</style>
