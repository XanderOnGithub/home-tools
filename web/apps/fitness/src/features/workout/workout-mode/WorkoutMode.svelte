<!--
  Workout mode: full screen, one exercise at a time, one set in focus.

  - The set you're on is a big card: reps and weight as − / + steppers
    (still typeable), pre-filled from last time ("Last time: 8 × 135 lb"),
    and one "Log set" button. Logged sets fold into short rows above it,
    the sets still to do into rows below; tapping any row puts it in focus
    (a logged one can be corrected or removed there).
  - Logging saves the whole session (so a refresh or a dead battery loses
    nothing) and starts the rest timer in the bottom bar: the plan's rest
    for that exercise, else 60 s (#35). When it ends: vibrate (Android) and
    a short chime. The next set is already in focus, so it can be changed
    while resting.
  - Timed sets take min + sec (phone number pads have no ":"); distance
    is km or mi per the profile's units, and optional.
  - Cardio is one entry (a run, a bike ride): a single row by default, no
    set number, no rest timer; "+ Add interval" adds more (#36).
  - Less at once: on phones the photos, how-to, and the "Why?" behind the
    rep target sit in a sheet behind the exercise's thumbnail; wide
    screens have room to show them beside the sets. The list of every
    exercise (jump to one, "+ Add exercise") is a sheet too.
  - The screen stays on while this is open (where the browser allows).
  - "Leave" keeps the workout in progress (home offers Resume);
    "Finish" stamps the end time and shows the summary (#55).
-->
<script lang="ts">
  import { onDestroy, onMount, tick } from 'svelte'
  import { EmptyState } from '@home-tools/ui/components/empty-state'
  import { LoadError } from '@home-tools/ui/components/load-error'
  import { getCatalog, getExercise, label, preferredIds, primaryMuscles, type Exercise } from '@/features/exercises'
  import { ExercisePhotos } from '@/features/exercises/exercise-photos'
  import { ExercisePicker } from '@/features/exercises/exercise-picker'
  import { Sheet } from '@/components/sheet'
  import { Stepper } from '@/components/stepper'
  import { ToolMascot } from '@home-tools/ui/tool-mascot'
  import { appTool } from '@home-tools/ui/tools'
  import type { Profile } from '@home-tools/ui/profiles/types'
  import { DEFAULT_REST_SEC, getPlans, type Plan } from '@/features/plans'
  import { playChime, unlockChime } from '@/features/workout/chime'
  import { RestTimer } from '@/features/workout/rest-timer'
  import { WorkoutSummary } from '@/features/workout/workout-summary'
  import { progressTip, repTarget, type RepTarget } from '@/features/training/guidance'
  import {
    getRecentSessions,
    lastSets,
    saveSession,
    type Session,
    type SetEntry,
  } from '@/features/sessions'
  import { router } from '@home-tools/ui/router'
  import { formatDuration, kgToLb, kmToM, lbToKg, miToM, mToKm, mToMi, parseNumber } from '@home-tools/ui/units'
  import { keepScreenOn } from '@/wake-lock'

  let { profile, sessionId, goal }: { profile: Profile; sessionId: string; goal?: string } = $props()

  const DEFAULT_SETS = 3
  // A run or a ride is one effort, not sets with rests in between.
  const isCardio = (ex: Exercise | null) => ex?.category === 'cardio'

  // One editable row per set. Values are kept as typed text; `done` rows
  // are the ones saved to the server. `fromKg`/`fromM` remember the exact
  // stored value a pre-filled one came from: lb and mi are shown rounded
  // (84 kg → "185.2"), and converting that text back would drift.
  type Row = {
    reps: string
    weight: string
    min: string // duration = min + sec
    sec: string
    distance: string
    done: boolean
    fromKg?: { kg: number; shown: string }
    fromM?: { m: number; shown: string }
  }
  // restSec: this exercise's rest, from the plan; ±15 s changes it for
  // the rest of this workout.
  type Step = { exercise: Exercise | null; exerciseId: string; rows: Row[]; last: SetEntry[]; restSec: number }

  let session = $state<Session | null>(null)
  let history: Session[] = [] // recent sessions, for "Last:" and pre-fills
  let plan: Plan | undefined // the plan this workout started from, if any
  let allPlans: Plan[] = [] // the household's, for the picker's "show first"
  let preferred = $state<string[]>([]) // the picker's "show first": yours, then the household's
  let finished = $state<Session | null>(null) // set by Finish: the summary replaces the workout
  let planGoal = $state<string | undefined>() // the plan's own goal, if it has one (#56)
  let steps = $state<Step[]>([])
  let step = $state(0)
  let status = $state<'loading' | 'ready' | 'missing' | 'error'>('loading')
  let saveError = $state('')
  let announce = $state('') // screen reader live region
  let confirmingFinish = $state(false)
  let finishing = $state(false)

  let restStep = 0 // whose rest is running, for ±15 s
  let restEndsAt = $state<number | null>(null)
  let restTotal = $state(DEFAULT_REST_SEC)
  let now = $state(Date.now())

  let imperial = $derived(profile.units === 'imperial')
  let unit = $derived(imperial ? 'lb' : 'kg')
  const round1 = (n: number) => Math.round(n * 10) / 10
  const showWeight = (kg: number) => String(round1(imperial ? kgToLb(kg) : kg))
  let distUnit = $derived(imperial ? 'mi' : 'km')
  const showDistance = (m: number) => String(Math.round((imperial ? mToMi(m) : mToKm(m)) * 100) / 100)

  async function load() {
    status = 'loading'
    try {
      const [recent, plans] = await Promise.all([getRecentSessions(profile.id), getPlans()])
      const s = recent.find((h) => h.id === sessionId)
      if (!s) {
        status = 'missing'
        return
      }
      history = recent
      allPlans = plans
      plan = plans.find((p) => p.id === s.plan_id)
      planGoal = plan?.goal
      const exercises = await Promise.all(s.entries.map((e) => getExercise(e.exercise_id).catch(() => null)))
      steps = s.entries.map((entry, i) => makeStep(entry.exercise_id, exercises[i], entry.sets))
      session = s
      // Resume at the first exercise that still has sets to do.
      const firstOpen = steps.findIndex((st) => st.rows.some((r) => !r.done))
      step = firstOpen === -1 ? Math.max(0, steps.length - 1) : firstOpen
      status = 'ready'
    } catch (err) {
      console.error('Loading workout failed:', err)
      status = 'error'
    }
  }
  load()

  /**
   * One exercise's rows: done sets keep their values; the rest are
   * pre-filled from last time. How many rows: the plan's suggestion, else
   * as many as last time, else DEFAULT_SETS (never fewer than are done).
   */
  function makeStep(exerciseId: string, exercise: Exercise | null, doneSets: SetEntry[]): Step {
    const last = lastSets(history, exerciseId, sessionId)
    const suggested = plan?.exercises.find((p) => p.exercise_id === exerciseId)?.suggested_sets
    const planned = Math.max(
      doneSets.length,
      suggested ?? (isCardio(exercise) ? 1 : last.length || DEFAULT_SETS),
    )
    const rows = Array.from({ length: planned }, (_, n): Row => {
      const done = doneSets[n]
      const src = done ?? last[n] ?? last.at(-1)
      const weight = src?.weight_kg ? showWeight(src.weight_kg) : ''
      const distance = src?.distance_m ? showDistance(src.distance_m) : ''
      return {
        reps: src?.reps ? String(src.reps) : '',
        weight,
        min: src?.duration_sec ? String(Math.floor(src.duration_sec / 60)) : '',
        sec: src?.duration_sec ? String(src.duration_sec % 60) : '',
        distance,
        done: !!done,
        fromKg: src?.weight_kg ? { kg: src.weight_kg, shown: weight } : undefined,
        fromM: src?.distance_m ? { m: src.distance_m, shown: distance } : undefined,
      }
    })
    const restSec = plan?.exercises.find((p) => p.exercise_id === exerciseId)?.rest_sec || DEFAULT_REST_SEC
    return { exercise, exerciseId, rows, last, restSec }
  }

  // "+ Add exercise": the catalog is loaded on first open only.
  let picking = $state(false)
  let catalog = $state<Exercise[]>([])
  let inWorkout = $derived(new Set(steps.map((st) => st.exerciseId)))

  async function openPicker() {
    try {
      catalog = await getCatalog()
      preferred = preferredIds(history.flatMap((s) => s.entries.filter((e) => e.sets.length > 0).map((e) => e.exercise_id)), allPlans)
      picking = true
    } catch (err) {
      saveError = `Couldn't load exercises. ${(err as Error).message}`
    }
  }

  // Picker toggle: add at the end and show it; tapping an added one again
  // takes it back out, unless sets are already logged for it.
  async function toggleExercise(ex: Exercise) {
    const at = steps.findIndex((st) => st.exerciseId === ex.id)
    if (at === -1) {
      steps.push(makeStep(ex.id, ex, []))
      step = steps.length - 1
      announce = `${ex.name} added.`
      if (!(await persist())) {
        steps.pop()
        step = Math.max(0, Math.min(step, steps.length - 1))
      }
      return
    }
    if (steps[at].rows.some((r) => r.done)) {
      announce = `${ex.name} has logged sets; remove them first.`
      return
    }
    const [removedStep] = steps.splice(at, 1)
    step = Math.max(0, Math.min(step, steps.length - 1))
    announce = `${ex.name} removed.`
    if (!(await persist())) steps.splice(at, 0, removedStep)
  }

  let stopWakeLock: () => void = () => {}
  let ticker: ReturnType<typeof setInterval>
  onMount(() => {
    stopWakeLock = keepScreenOn()
    ticker = setInterval(() => (now = Date.now()), 250)
  })
  onDestroy(() => {
    stopWakeLock()
    clearInterval(ticker)
  })

  // Rest over: buzz (where supported), announce, close the timer.
  $effect(() => {
    if (restEndsAt !== null && now >= restEndsAt) {
      restEndsAt = null
      navigator.vibrate?.([200, 100, 200])
      playChime()
      announce = 'Rest over. Next set.'
    }
  })

  let current = $derived(steps[step])

  // The set in focus: the one tapped, else the first not yet logged
  // (-1 when every set of this exercise is logged).
  let picked = $state<number | null>(null)
  let firstOpen = $derived(current ? current.rows.findIndex((r) => !r.done) : -1)
  let active = $derived(picked !== null && current && picked < current.rows.length ? picked : firstOpen)
  let exerciseDone = $derived(!!current && current.rows.length > 0 && current.rows.every((r) => r.done))
  let target = $derived<RepTarget | null>(current?.exercise ? repTarget(current.exercise, planGoal ?? goal) : null)
  let nextStep = $derived(steps[step + 1])

  let howOpen = $state(false) // the exercise's photos + how-to (phones)
  let listOpen = $state(false) // every exercise in this workout
  const mascot = appTool()
  // − / + on weight: the smallest common plate pair.
  let weightStep = $derived(imperial ? 5 : 2.5)
  let elapsed = $derived.by(() => {
    if (!session) return ''
    const sec = Math.max(0, Math.floor((now - Date.parse(session.started_at)) / 1000))
    const h = Math.floor(sec / 3600)
    const m = Math.floor((sec % 3600) / 60)
    const s = String(sec % 60).padStart(2, '0')
    return h ? `${h}:${String(m).padStart(2, '0')}:${s}` : `${m}:${s}`
  })
  let setsDone = $derived(steps.reduce((n, st) => n + st.rows.filter((r) => r.done).length, 0))

  const tracks = (ex: Exercise | null, metric: Exercise['metrics'][number]) =>
    ex ? ex.metrics.includes(metric) : metric === 'reps' || metric === 'weight'

  /** Row → API set, or an error message (mirrors the server's Set rules). */
  function toSet(row: Row, ex: Exercise | null): SetEntry | string {
    const set: SetEntry = {}
    if (tracks(ex, 'reps')) {
      const reps = parseNumber(row.reps)
      if (!(Number.isInteger(reps) && reps > 0)) return 'Enter the reps.'
      set.reps = reps
    }
    if (tracks(ex, 'weight')) {
      const w = parseNumber(row.weight)
      if (row.weight.trim() === '' && ex?.bodyweight) {
        // Bodyweight only: no added weight.
      } else if (!(w > 0)) {
        return ex?.bodyweight ? 'Enter added weight, or leave it empty.' : `Enter the weight in ${unit}.`
      } else if (row.fromKg && row.weight === row.fromKg.shown) {
        set.weight_kg = row.fromKg.kg // untouched pre-fill: keep the exact value
      } else {
        // 0.01 kg precision, so lb reads back exactly as typed.
        set.weight_kg = Math.round((imperial ? lbToKg(w) : w) * 100) / 100
      }
    }
    if (tracks(ex, 'duration')) {
      // Either box may be empty (= 0): "0 min 45 sec" or just "2 min".
      const min = row.min.trim() === '' ? 0 : parseNumber(row.min)
      const sec = row.sec.trim() === '' ? 0 : parseNumber(row.sec)
      if (!(Number.isInteger(min) && min >= 0 && Number.isInteger(sec) && sec >= 0 && sec < 60) || min + sec === 0) {
        return 'Enter the time: minutes and seconds (0–59).'
      }
      set.duration_sec = min * 60 + sec
    }
    if (tracks(ex, 'distance')) {
      const d = parseNumber(row.distance)
      if (row.distance.trim() === '') {
        // Optional: not measured.
      } else if (!(d > 0)) {
        return `Enter the distance in ${distUnit}, or leave it empty.`
      } else if (row.fromM && row.distance === row.fromM.shown) {
        set.distance_m = row.fromM.m // untouched pre-fill: keep the exact value
      } else {
        set.distance_m = Math.round(imperial ? miToM(d) : kmToM(d)) // whole meters
      }
    }
    return set
  }

  /** Saves every done row; on failure the caller undoes its change. */
  async function persist(): Promise<boolean> {
    if (!session) return false
    const entries = steps.map((st) => ({
      exercise_id: st.exerciseId,
      sets: st.rows.filter((r) => r.done).map((r) => toSet(r, st.exercise) as SetEntry),
    }))
    try {
      session = await saveSession({ ...session, entries })
      saveError = ''
      return true
    } catch (err) {
      saveError = `Couldn't save. ${(err as Error).message}`
      return false
    }
  }

  let rowError = $state<{ step: number; row: number; message: string } | null>(null)

  /**
   * Logs set i (or saves changes to an already logged one). A new set
   * starts the rest timer, and focus moves on to the next open set.
   */
  async function logSet(i: number) {
    const row = current.rows[i]
    const result = toSet(row, current.exercise)
    if (typeof result === 'string') {
      rowError = { step, row: i, message: result }
      return
    }
    rowError = null
    unlockChime() // inside the tap, so the chime may play when rest ends
    if (row.done) {
      // A correction: it's already part of the workout.
      if (await persist()) {
        editing = null
        picked = null
        announce = `Set ${i + 1} updated.`
      }
      return
    }
    row.done = true
    if (!(await persist())) {
      row.done = false // undo: the server didn't take it
      return
    }
    picked = null
    const allDone = steps.every((st) => st.rows.every((r) => r.done))
    if (isCardio(current.exercise)) {
      announce = allDone ? 'All done. Finish when ready.' : `${current.exercise?.name} logged.`
    } else if (!allDone) {
      restStep = step
      restTotal = current.restSec
      restEndsAt = Date.now() + current.restSec * 1000
      announce = `Set ${i + 1} done. Rest ${formatDuration(current.restSec)}.`
    } else {
      announce = 'All sets done. Finish when ready.'
    }
    await tick()
    document.getElementById('log-set')?.focus()
  }

  /** Takes a logged set back to "not done" (it stays, with its values). */
  async function unlog(i: number) {
    dropEdit()
    const row = current.rows[i]
    row.done = false
    if (!(await persist())) {
      row.done = true
      return
    }
    announce = `Set ${i + 1} is no longer logged.`
  }

  // A logged set opened for a correction: its values as saved, so moving
  // on without "Save changes" puts them back (they'd otherwise ride along
  // with the next save).
  let editing: { row: Row; saved: Row } | null = null

  function dropEdit() {
    if (editing?.row.done) Object.assign(editing.row, editing.saved)
    editing = null
  }

  async function focusSet(i: number) {
    dropEdit()
    const row = current.rows[i]
    if (row.done) editing = { row, saved: { ...row } }
    picked = i
    rowError = null
    await tick()
    document.getElementById('log-set')?.focus()
  }

  function adjustRest(delta: number) {
    if (restEndsAt === null) return
    steps[restStep].restSec = Math.max(15, steps[restStep].restSec + delta)
    restEndsAt = Math.max(Date.now() + 5000, restEndsAt + delta * 1000)
    restTotal = Math.max(restTotal + delta, 15)
  }

  // The last removed set, so a mis-tap can be undone. Cleared by the
  // next removal or by moving to another exercise.
  let removed = $state<{ step: number; index: number; row: Row } | null>(null)

  async function removeSet(i: number) {
    dropEdit()
    const [row] = current.rows.splice(i, 1)
    removed = { step, index: i, row }
    rowError = null
    picked = null
    announce = `Set ${i + 1} removed.`
    // A completed set is part of the saved workout: save without it.
    if (row.done && !(await persist())) {
      current.rows.splice(i, 0, row) // put it back: the server didn't take it
      removed = null
      return
    }
    // Keep keyboard focus on the sets: the one now in focus, or "Add set".
    await tick()
    ;(document.getElementById('log-set') ?? document.querySelector<HTMLButtonElement>('.add-set'))?.focus()
  }

  async function undoRemove() {
    if (!removed) return
    const { step: at, index, row } = removed
    removed = null
    steps[at].rows.splice(index, 0, row)
    announce = `Set ${index + 1} restored.`
    if (row.done && !(await persist())) steps[at].rows.splice(index, 1)
  }

  function addSet() {
    dropEdit()
    const prev = current.rows.at(-1)
    current.rows.push({
      reps: prev?.reps ?? '',
      weight: prev?.weight ?? '',
      min: prev?.min ?? '',
      sec: prev?.sec ?? '',
      distance: prev?.distance ?? '',
      done: false,
      fromKg: prev?.fromKg,
      fromM: prev?.fromM,
    })
    picked = current.rows.length - 1
  }

  let heading = $state<HTMLHeadingElement>()

  async function askFinish() {
    confirmingFinish = true
    await tick()
    document.getElementById('finish-title')?.focus()
  }

  async function goTo(next: number) {
    dropEdit()
    step = next
    rowError = null
    removed = null
    picked = null
    listOpen = false
    await tick()
    heading?.focus() // announce the new exercise
  }

  async function finish() {
    if (!session) return
    finishing = true
    const ok = await persist()
    if (ok && session) {
      try {
        finished = await saveSession({ ...session, ended_at: new Date().toISOString() })
        await tick()
        document.getElementById('summary-title')?.focus()
        return
      } catch (err) {
        saveError = `Couldn't finish. ${(err as Error).message}`
      }
    }
    finishing = false
  }

  const lastLabel = (s: SetEntry | undefined) => {
    if (!s) return ''
    const parts = []
    if (s.reps) parts.push(`${s.reps}`)
    if (s.weight_kg) parts.push(`${showWeight(s.weight_kg)} ${unit}`)
    if (s.duration_sec) parts.push(formatDuration(s.duration_sec))
    if (s.distance_m) parts.push(`${showDistance(s.distance_m)} ${distUnit}`)
    return parts.join(' × ')
  }

  /** A row's values as typed, for the short rows: "10 × 135 lb". */
  function rowLabel(row: Row, ex: Exercise | null): string {
    const parts = []
    if (tracks(ex, 'reps') && row.reps.trim()) parts.push(tracks(ex, 'weight') ? row.reps : `${row.reps} reps`)
    if (tracks(ex, 'weight')) {
      if (row.weight.trim()) parts.push(`${row.weight} ${unit}`)
      else if (ex?.bodyweight) parts.push('bodyweight')
    }
    let text = parts.join(parts.length === 2 && row.weight.trim() ? ' × ' : ' · ')
    if (tracks(ex, 'duration') && (row.min.trim() || row.sec.trim())) {
      const sec = (parseNumber(row.min || '0') || 0) * 60 + (parseNumber(row.sec || '0') || 0)
      text = [text, formatDuration(sec)].filter(Boolean).join(' · ')
    }
    if (tracks(ex, 'distance') && row.distance.trim()) text = [text, `${row.distance} ${distUnit}`].filter(Boolean).join(' · ')
    return text || 'To do'
  }

  // The rest bar's "Next:": the set now in focus, or the next exercise.
  let restNext = $derived.by(() => {
    if (!current) return ''
    if (active !== -1) return `set ${active + 1} · ${rowLabel(current.rows[active], current.exercise)}`
    return nextStep ? (nextStep.exercise?.name ?? nextStep.exerciseId) : 'finish'
  })

  const setWord = (n: number) => (n === 1 ? 'set' : 'sets')
</script>

{#snippet howTo()}
  {#if current?.exercise}
    {@const ex = current.exercise}
    {#key current.exerciseId}
      <ExercisePhotos images={ex.images ?? []} name={ex.name} />
    {/key}
    <p class="works">Works {primaryMuscles(ex).map(label).join(', ').toLowerCase()}</p>
    {#if ex.instructions?.length}
      <h2 class="guide-title">How to do it</h2>
      <ol class="steps">
        {#each ex.instructions as line, i (i)}<li>{line}</li>{/each}
      </ol>
    {/if}
    {#if target}
      <h2 class="guide-title">Why {target.min}–{target.max} reps, {target.effort}?</h2>
      <p class="why">
        Stopping a little before you couldn't do another rep is close enough to make you stronger, and far enough to
        recover in 2–3 days; going all the way to failure every set adds a day or two. Once every set reaches
        {target.max}, it's time for a bit more weight and back to {target.min}: that's how you keep getting stronger.
      </p>
    {/if}
  {/if}
{/snippet}

{#if finished}
  <WorkoutSummary
    {profile}
    session={finished}
    exercises={new Map(steps.flatMap((st) => (st.exercise ? [[st.exerciseId, st.exercise] as const] : [])))}
  />
{:else}
<div class="workout">
  <header class="top">
    <a class="btn btn-quiet leave" href="/">
      <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M15 6l-6 6 6 6" /></svg>
      Leave
    </a>
    <span class="elapsed" aria-label="Elapsed time">{elapsed}</span>
    {#if status === 'ready'}
      <button type="button" class="btn btn-secondary btn-sm" onclick={askFinish}>Finish</button>
    {/if}
  </header>

  <p class="visually-hidden" role="status">{announce}</p>

  {#if status === 'missing'}
    <p class="message">This workout doesn't exist anymore. <a href="/">Go home</a></p>
  {:else if status === 'error'}
    <div class="message">
      <LoadError what="the workout" onretry={load} />
    </div>
  {:else if status === 'ready'}
    <div class="progress" aria-hidden="true">
      {#each steps as st, i (st.exerciseId)}
        <span class:done={st.rows.length > 0 && st.rows.every((r) => r.done)} class:current={i === step}></span>
      {/each}
    </div>

    <main class="main">
      {#if confirmingFinish}
        <section class="finish" aria-labelledby="finish-title">
          <h1 id="finish-title" tabindex="-1">Finish workout?</h1>
          <p>
            {setsDone}
            {setWord(setsDone)} logged in {elapsed}. Sets you didn't log aren't saved.
          </p>
          <div class="finish-actions">
            <button type="button" class="btn btn-secondary" onclick={() => (confirmingFinish = false)}>Keep going</button>
            <button type="button" class="btn btn-primary" onclick={finish} disabled={finishing}>
              {finishing ? 'Saving…' : 'Finish'}
            </button>
          </div>
          {#if saveError}<p class="error" role="alert">{saveError}</p>{/if}
        </section>
      {:else if !current}
        <section class="empty">
          <h1 class="visually-hidden" bind:this={heading} tabindex="-1">Empty workout</h1>
          <EmptyState title="Empty workout" description="Add exercises as you go; each one starts with what you did last time.">
            {#snippet action()}
              <button type="button" class="btn btn-primary" onclick={openPicker}>+ Add exercise</button>
            {/snippet}
          </EmptyState>
          {#if saveError}<p class="error" role="alert">{saveError}</p>{/if}
        </section>
      {:else}
        {@const ex = current.exercise}
        {@const cardio = isCardio(ex)}
        <div class="layout">
          <div class="focus">
            <div class="exercise">
              {#if ex?.images?.length}
                <button type="button" class="thumb" aria-label="How to do {ex.name}" onclick={() => (howOpen = true)}>
                  <img src="/images/{ex.images[0]}" alt="" />
                </button>
              {/if}
              <div class="titles">
                <button type="button" class="eyebrow" onclick={() => (listOpen = true)}>
                  Exercise {step + 1} of {steps.length}
                  <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M6 9l6 6 6-6" /></svg>
                </button>
                <h1 bind:this={heading} tabindex="-1">{ex?.name ?? current.exerciseId}</h1>
                {#if ex}
                  <button type="button" class="how-link" onclick={() => (howOpen = true)}>How to do it</button>
                {/if}
              </div>
            </div>

            {#if ex && target}
              <p class="tip">{progressTip(ex, target, current.last)}</p>
            {/if}

            <ol class="sets" aria-label="Sets">
              {#each current.rows as row, i (i)}
                {@const last = current.last[i]}
                {#if i === active}
                  <li class="card" class:logged={row.done} aria-current="step">
                    <div class="card-head">
                      <span class="card-title">
                        {#if cardio}
                          {current.rows.length > 1 ? `Interval ${i + 1} of ${current.rows.length}` : 'Log your session'}
                        {:else}
                          Set {i + 1} of {current.rows.length}
                        {/if}
                        {#if row.done}<span class="logged-tag">Logged</span>{/if}
                      </span>
                      {#if last}<span class="last">Last time: {lastLabel(last)}</span>{/if}
                    </div>

                    <div class="inputs">
                      {#if tracks(ex, 'reps')}
                        <Stepper bind:value={row.reps} unit="reps" label="Reps, set {i + 1}" />
                      {/if}
                      {#if tracks(ex, 'weight')}
                        <Stepper
                          bind:value={row.weight}
                          step={weightStep}
                          unit={ex?.bodyweight ? `${unit} added` : unit}
                          label="Weight in {unit}, set {i + 1}"
                          inputmode="decimal"
                          maxlength={5}
                          placeholder={ex?.bodyweight ? 'BW' : ''}
                          allowEmpty={!!ex?.bodyweight}
                        />
                      {/if}
                      {#if tracks(ex, 'duration')}
                        <div class="time">
                          <label class="big">
                            <input type="text" inputmode="numeric" maxlength="3" bind:value={row.min} placeholder="0" />
                            <span>min<span class="visually-hidden">, {cardio ? 'interval' : 'set'} {i + 1}</span></span>
                          </label>
                          <span class="colon" aria-hidden="true">:</span>
                          <label class="big">
                            <input type="text" inputmode="numeric" maxlength="2" bind:value={row.sec} placeholder="00" />
                            <span>sec<span class="visually-hidden">, {cardio ? 'interval' : 'set'} {i + 1}</span></span>
                          </label>
                        </div>
                      {/if}
                      {#if tracks(ex, 'distance')}
                        <label class="big">
                          <input type="text" inputmode="decimal" maxlength="6" bind:value={row.distance} placeholder="0" />
                          <span>{distUnit}, optional<span class="visually-hidden">, {cardio ? 'interval' : 'set'} {i + 1}</span></span>
                        </label>
                      {/if}
                    </div>

                    {#if target && tracks(ex, 'reps')}
                      <p class="aim">Aim for <strong>{target.min}–{target.max} reps</strong> · {target.effort}</p>
                    {/if}

                    {#if rowError?.step === step && rowError.row === i}
                      <p class="error" role="alert">{rowError.message}</p>
                    {/if}

                    <button type="button" id="log-set" class="btn btn-primary log" onclick={() => logSet(i)}>
                      <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M5 12l5 5 9-10" /></svg>
                      {row.done ? 'Save changes' : cardio ? 'Log it' : 'Log set'}
                    </button>

                    <div class="card-actions">
                      {#if row.done}
                        <button type="button" class="btn btn-quiet btn-sm" onclick={() => unlog(i)}>Not done yet</button>
                      {/if}
                      <button type="button" class="btn btn-quiet btn-sm" onclick={() => removeSet(i)}>
                        Remove {cardio ? 'interval' : 'set'}
                      </button>
                    </div>
                  </li>
                {:else}
                  <li>
                    <button type="button" class="row" class:done={row.done} onclick={() => focusSet(i)}>
                      <span class="mark" aria-hidden="true">
                        {#if row.done}
                          <svg viewBox="0 0 24 24"><path d="M5 12l5 5 9-10" /></svg>
                        {:else}
                          {i + 1}
                        {/if}
                      </span>
                      <span class="row-text">
                        <span class="visually-hidden">{cardio ? 'Interval' : 'Set'} {i + 1}, {row.done ? 'logged' : 'to do'}:</span>
                        {rowLabel(row, ex)}
                      </span>
                      <span class="row-action" aria-hidden="true">{row.done ? 'Edit' : ''}</span>
                    </button>
                  </li>
                {/if}
              {/each}
            </ol>

            {#if exerciseDone && active === -1}
              <div class="done-panel" role="group" aria-label="Exercise done">
                {#if mascot}<span class="done-mascot"><ToolMascot tool={mascot} /></span>{/if}
                <div>
                  <p class="done-title">
                    {cardio ? 'Logged' : `All ${current.rows.length} ${setWord(current.rows.length)} done`}
                  </p>
                  <p class="done-next">
                    {nextStep ? `Up next: ${nextStep.exercise?.name ?? nextStep.exerciseId}` : 'That was the last one. Finish when ready.'}
                  </p>
                </div>
              </div>
            {/if}

            {#if removed && removed.step === step}
              <p class="undo">
                {cardio ? 'Interval' : 'Set'} {removed.index + 1} removed.
                <button type="button" class="btn btn-quiet btn-sm" onclick={undoRemove}>Undo</button>
              </p>
            {/if}

            <div class="adders">
              <button type="button" class="btn btn-quiet btn-sm add-set" onclick={addSet}>
                {cardio ? '+ Add interval' : '+ Add set'}
              </button>
            </div>
            {#if saveError}<p class="error" role="alert">{saveError}</p>{/if}
          </div>

          <!-- Wide screens: room for the photos and how-to beside the sets. -->
          <aside class="guide" aria-label="How to do it">
            {@render howTo()}
          </aside>
        </div>
      {/if}
    </main>

    {#if !confirmingFinish && current}
      <footer class="bottom">
        {#if restEndsAt !== null}
          <RestTimer
            endsAt={restEndsAt}
            total={restTotal}
            {now}
            next={restNext}
            onadjust={adjustRest}
            onskip={() => (restEndsAt = null)}
          />
        {:else}
          <div class="nav">
            <button
              type="button"
              class="btn btn-secondary prev"
              aria-label="Previous exercise"
              disabled={step === 0}
              onclick={() => goTo(step - 1)}
            >
              <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M15 6l-6 6 6 6" /></svg>
            </button>
            {#if nextStep}
              <button
                type="button"
                class="btn {exerciseDone ? 'btn-primary' : 'btn-secondary'} next"
                onclick={() => goTo(step + 1)}
              >
                <span class="next-label">
                  <span class="next-kicker">{exerciseDone ? 'Next' : 'Skip to'}</span>
                  <span class="next-name">{nextStep.exercise?.name ?? nextStep.exerciseId}</span>
                </span>
                <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M9 6l6 6-6 6" /></svg>
              </button>
            {:else}
              <button
                type="button"
                class="btn {steps.every((st) => st.rows.every((r) => r.done)) ? 'btn-primary' : 'btn-secondary'} next"
                onclick={askFinish}
              >
                Finish workout
              </button>
            {/if}
          </div>
        {/if}
      </footer>
    {/if}
  {/if}

  <ExercisePicker
    bind:open={picking}
    {catalog}
    selected={inWorkout}
    {preferred}
    ontoggle={toggleExercise}
  />

  <Sheet bind:open={howOpen} title={current?.exercise?.name ?? 'How to do it'}>
    <div class="how-sheet">{@render howTo()}</div>
  </Sheet>

  <Sheet bind:open={listOpen} title="This workout">
    <ol class="ex-list">
      {#each steps as st, i (st.exerciseId)}
        {@const done = st.rows.filter((r) => r.done).length}
        <li>
          <button type="button" class="ex-row" class:current={i === step} aria-current={i === step ? 'step' : undefined} onclick={() => goTo(i)}>
            <span class="mark" class:all={st.rows.length > 0 && done === st.rows.length} aria-hidden="true">
              {#if st.rows.length > 0 && done === st.rows.length}
                <svg viewBox="0 0 24 24"><path d="M5 12l5 5 9-10" /></svg>
              {:else}
                {i + 1}
              {/if}
            </span>
            <span class="ex-text">
              <span class="ex-name">{st.exercise?.name ?? st.exerciseId}</span>
              <span class="ex-sets">
                {isCardio(st.exercise) ? (done ? 'Logged' : 'Not yet') : `${done} of ${st.rows.length} ${setWord(st.rows.length)}`}
              </span>
            </span>
          </button>
        </li>
      {/each}
    </ol>
    {#snippet footer()}
      <button
        type="button"
        class="btn btn-secondary add-exercise"
        onclick={() => {
          listOpen = false
          openPicker()
        }}
      >
        + Add exercise
      </button>
    {/snippet}
  </Sheet>
</div>
{/if}

<style>
  .workout {
    display: flex;
    flex-direction: column;
    width: min(40rem, 100%);
    min-height: 100dvh;
    margin: 0 auto;
  }

  .top {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: var(--space-3);
    padding: var(--space-2) var(--space-3);
  }

  .leave {
    padding-left: var(--space-2);
  }

  svg {
    fill: none;
    stroke: currentColor;
    stroke-width: 2;
    stroke-linecap: round;
    stroke-linejoin: round;
  }

  .leave svg,
  .eyebrow svg,
  .nav svg {
    width: 1.25rem;
    height: 1.25rem;
  }

  .elapsed {
    font-weight: var(--weight-bold);
    font-variant-numeric: tabular-nums;
  }

  /* One segment per exercise: done = filled, current = dark. */
  .progress {
    display: flex;
    gap: var(--space-1);
    padding: 0 var(--space-4);
  }

  .progress span {
    flex: 1;
    height: 0.375rem;
    border-radius: var(--radius-full);
    background: var(--color-border);
  }

  .progress .done {
    background: var(--color-accent);
  }

  .progress .current:not(.done) {
    background: var(--color-text);
  }

  .main {
    display: flex;
    flex: 1;
    flex-direction: column;
    padding: var(--space-5) var(--space-4) var(--space-6);
  }

  .message {
    padding: var(--space-6) var(--space-4);
  }

  .layout,
  .focus {
    display: flex;
    flex-direction: column;
    gap: var(--space-4);
  }

  /* Phones: the guide lives in a sheet behind the thumbnail. */
  .guide {
    display: none;
  }

  /* ---- Exercise header ---- */
  .exercise {
    display: flex;
    align-items: center;
    gap: var(--space-4);
  }

  .thumb {
    flex: none;
    width: 4.5rem;
    height: 4.5rem;
    padding: 0;
    overflow: hidden;
    border: 1px solid var(--color-border);
    border-radius: var(--radius-lg);
    background: var(--color-photo-bg);
    box-shadow: var(--edge-card);
    cursor: pointer;
    transition: translate var(--duration-fast) var(--ease-out);
  }

  .thumb:active {
    translate: 0 1px;
  }

  .thumb img {
    width: 100%;
    height: 100%;
    object-fit: cover;
  }

  .titles {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: var(--space-1);
    min-width: 0;
  }

  .eyebrow,
  .how-link {
    display: inline-flex;
    align-items: center;
    gap: var(--space-1);
    padding: 0;
    border: none;
    background: none;
    font-size: var(--text-sm);
    font-weight: var(--weight-semibold);
    cursor: pointer;
  }

  .eyebrow {
    color: var(--color-text-muted);
  }

  .eyebrow svg {
    width: 1rem;
    height: 1rem;
  }

  .how-link {
    color: var(--color-accent-text);
  }

  @media (hover: hover) and (pointer: fine) {
    .eyebrow:hover,
    .how-link:hover {
      text-decoration: underline;
    }
  }

  h1 {
    font-size: var(--text-xl);
    font-weight: var(--weight-bold);
    line-height: var(--leading-tight);
    text-wrap: balance;
  }

  h1:focus {
    outline: none;
  }

  .tip {
    margin: 0;
    color: var(--color-text-muted);
    font-size: var(--text-sm);
    line-height: var(--leading-normal);
  }

  /* ---- Sets ---- */
  .sets {
    display: flex;
    flex-direction: column;
    gap: var(--space-2);
    margin: 0;
    padding: 0;
    list-style: none;
  }

  /* Short rows: sets logged and still to do. */
  .row {
    display: flex;
    align-items: center;
    gap: var(--space-3);
    width: 100%;
    min-height: 3rem;
    padding: var(--space-2) var(--space-4) var(--space-2) var(--space-2);
    border: 1px solid var(--color-border);
    border-radius: var(--radius-md);
    background: var(--color-surface);
    color: var(--color-text-muted);
    font-size: var(--text-base);
    font-weight: var(--weight-semibold);
    font-variant-numeric: tabular-nums;
    text-align: left;
    cursor: pointer;
    transition: background var(--duration-fast) var(--ease-out);
  }

  .row.done {
    border-color: transparent;
    background: var(--color-accent-subtle);
    color: var(--color-text);
  }

  @media (hover: hover) and (pointer: fine) {
    .row:hover {
      background: var(--color-surface-sunken);
    }

    .row.done:hover {
      background: var(--color-accent-subtle);
      border-color: var(--color-accent);
    }
  }

  .mark {
    display: grid;
    flex: none;
    place-items: center;
    width: 2rem;
    height: 2rem;
    border: 2px solid var(--color-border-strong);
    border-radius: var(--radius-full);
    font-size: var(--text-sm);
    font-weight: var(--weight-bold);
  }

  .row.done .mark,
  .ex-row .mark.all {
    border-color: var(--color-accent);
    background: var(--color-accent);
    color: var(--color-on-accent);
  }

  .mark svg {
    width: 1.1rem;
    height: 1.1rem;
    stroke-width: 3;
  }

  .row-text {
    flex: 1;
    min-width: 0;
  }

  .row-action {
    color: var(--color-accent-text);
    font-size: var(--text-sm);
  }

  /* The set in focus. */
  .card {
    display: flex;
    flex-direction: column;
    gap: var(--space-4);
    padding: var(--space-4);
    border: 2px solid var(--color-accent);
    border-radius: var(--radius-lg);
    background: var(--color-surface);
    box-shadow: 0 var(--depth-card) 0 var(--color-accent-edge);
  }

  .card.logged {
    border-color: var(--color-border-strong);
    box-shadow: var(--edge-card);
  }

  .card-head {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    justify-content: space-between;
    gap: var(--space-1) var(--space-3);
  }

  .card-title {
    display: inline-flex;
    align-items: center;
    gap: var(--space-2);
    font-weight: var(--weight-bold);
  }

  .logged-tag {
    padding: 0 var(--space-2);
    border-radius: var(--radius-full);
    background: var(--color-accent-subtle);
    color: var(--color-accent-text);
    font-size: var(--text-xs);
    font-weight: var(--weight-semibold);
  }

  .last {
    color: var(--color-text-muted);
    font-size: var(--text-sm);
    font-variant-numeric: tabular-nums;
  }

  .inputs {
    display: grid;
    /* Two side by side when there's room (reps | weight), else stacked. */
    grid-template-columns: repeat(auto-fit, minmax(13rem, 1fr));
    gap: var(--space-3) var(--space-5);
  }

  .time {
    display: flex;
    align-items: flex-start;
    justify-content: center;
    gap: var(--space-1);
  }

  .colon {
    padding-top: var(--space-2);
    font-size: var(--text-2xl);
    font-weight: var(--weight-extrabold);
  }

  .big {
    display: flex;
    flex-direction: column;
    align-items: center;
    color: var(--color-text-muted);
    font-size: var(--text-sm);
    font-weight: var(--weight-semibold);
  }

  .big input {
    width: 5rem;
    min-height: 3.25rem;
    padding: 0;
    color: var(--color-text);
    font-size: var(--text-3xl);
    font-weight: var(--weight-extrabold);
    font-variant-numeric: tabular-nums;
    line-height: 1;
    text-align: center;
  }

  /* Faint, so an empty box never reads as a value. */
  .big input::placeholder {
    color: var(--color-text-muted);
    opacity: 0.45;
  }

  .aim {
    margin: 0;
    color: var(--color-text-muted);
    font-size: var(--text-sm);
    text-align: center;
  }

  .aim strong {
    color: var(--color-text);
  }

  .log {
    min-height: 3.5rem;
    font-size: var(--text-base);
    font-weight: var(--weight-bold);
  }

  .log svg {
    width: 1.375rem;
    height: 1.375rem;
    stroke-width: 3;
  }

  .card-actions {
    display: flex;
    justify-content: center;
    gap: var(--space-2);
    margin: calc(-1 * var(--space-2)) 0 calc(-1 * var(--space-2));
  }

  /* Every set of this exercise logged. */
  .done-panel {
    display: flex;
    align-items: center;
    gap: var(--space-4);
    padding: var(--space-4);
    border: 1px solid var(--color-border);
    border-radius: var(--radius-lg);
    background: var(--color-surface);
    box-shadow: var(--edge-card);
  }

  .done-mascot {
    flex: none;
    width: 3.5rem;
  }

  .done-title,
  .done-next {
    margin: 0;
  }

  .done-title {
    font-weight: var(--weight-bold);
  }

  .done-next {
    color: var(--color-text-muted);
    font-size: var(--text-sm);
  }

  .undo {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    margin: 0;
    color: var(--color-text-muted);
  }

  .error {
    margin: 0;
    color: var(--color-danger-text);
  }

  .adders {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-2);
    margin-top: calc(-1 * var(--space-2));
  }

  /* ---- The guide (sheet on phones, a column on wide screens) ---- */
  .works {
    margin: var(--space-3) 0 0;
    color: var(--color-text-muted);
    font-size: var(--text-sm);
  }

  .works::first-letter {
    text-transform: uppercase;
  }

  .guide-title {
    margin-top: var(--space-5);
    font-size: var(--text-base);
    font-weight: var(--weight-bold);
  }

  .steps {
    display: flex;
    flex-direction: column;
    gap: var(--space-2);
    margin: var(--space-2) 0 0;
    padding-left: var(--space-5);
    line-height: var(--leading-normal);
  }

  .why {
    margin: var(--space-2) 0 0;
    line-height: var(--leading-normal);
  }

  /* ---- Exercise list sheet ---- */
  .ex-list {
    display: flex;
    flex-direction: column;
    gap: var(--space-1);
    margin: 0;
    padding: 0;
    list-style: none;
  }

  .ex-row {
    display: flex;
    align-items: center;
    gap: var(--space-3);
    width: 100%;
    min-height: 3.5rem;
    padding: var(--space-2) var(--space-3);
    border: 1px solid transparent;
    border-radius: var(--radius-md);
    background: none;
    color: var(--color-text);
    text-align: left;
    cursor: pointer;
  }

  .ex-row.current {
    border-color: var(--color-accent);
    background: var(--color-accent-subtle);
  }

  @media (hover: hover) and (pointer: fine) {
    .ex-row:not(.current):hover {
      background: var(--color-surface-sunken);
    }
  }

  .ex-row .mark {
    color: var(--color-text-muted);
  }

  .ex-text {
    display: flex;
    flex-direction: column;
    min-width: 0;
  }

  .ex-name {
    font-weight: var(--weight-semibold);
  }

  .ex-sets {
    color: var(--color-text-muted);
    font-size: var(--text-sm);
  }

  .add-exercise {
    width: 100%;
  }

  /* ---- Empty, finish ---- */
  .empty,
  .finish {
    display: flex;
    flex-direction: column;
    gap: var(--space-4);
  }

  .finish p {
    margin: 0;
  }

  .finish-actions {
    display: flex;
    gap: var(--space-3);
  }

  /* ---- Bottom bar: the next exercise, or the rest timer ---- */
  .bottom {
    position: sticky;
    bottom: 0;
    padding: var(--space-3) var(--space-4) calc(var(--space-3) + env(safe-area-inset-bottom));
    border-top: 1px solid var(--color-border);
    background: var(--color-bg);
  }

  .nav {
    display: flex;
    gap: var(--space-3);
  }

  .prev {
    flex: none;
    width: 3rem;
    padding: 0;
  }

  .next {
    flex: 1;
    min-width: 0;
    min-height: 3rem;
  }

  .next-label {
    display: flex;
    flex: 1;
    flex-direction: column;
    align-items: flex-start;
    min-width: 0;
    line-height: 1.2;
  }

  .next-kicker {
    font-size: var(--text-xs);
    font-weight: var(--weight-medium);
    opacity: 0.8;
  }

  .next-name {
    max-width: 100%;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  /* ---- Wide screens: the sets, and the guide beside them ---- */
  @media (min-width: 60rem) {
    .workout {
      width: min(68rem, 100%);
    }

    .layout {
      display: grid;
      grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
      align-items: start;
      gap: var(--space-7);
    }

    .guide {
      display: block;
    }

    .thumb,
    .how-link {
      display: none;
    }

    .bottom .nav {
      max-width: calc(50% - var(--space-5));
    }
  }
</style>
