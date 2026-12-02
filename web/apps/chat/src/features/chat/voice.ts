// The chat's babble voice (an option, off by default): every letter of a
// reply is a tiny pitched blip, so the chat "talks" in a made-up,
// sing-song voice while its words type out. All synthesized here with
// the Web Audio API: no recordings, nothing downloaded.

let ctx: AudioContext | null = null

/**
 * Browsers only allow sound after a tap or key press, so this is called
 * from one (Send, the voice switch) before the first blip.
 */
export function wakeVoice(): void {
  try {
    ctx ??= new AudioContext()
    void ctx.resume()
  } catch {
    ctx = null // no Web Audio: the text still types out, silently
  }
}

// A rough mouth shape per vowel (its first formant, Hz): the filter makes
// "a" sound open and "i" thin, which is most of what makes it sound like
// talking rather than beeping.
const VOWELS: Record<string, number> = { a: 900, e: 600, i: 350, o: 550, u: 400, y: 380 }

const BASE = 320 // the chat's voice: a little high, friendly

/** One blip for ch; spaces and punctuation are silent (the pause is the caller's). */
export function blip(ch: string): void {
  if (!ctx || ctx.state !== 'running') return
  const c = ch.toLowerCase()
  if (!/[a-z0-9]/.test(c)) return
  const code = c.charCodeAt(0)
  // Each letter its own note in a pentatonic-ish range, plus a little wobble.
  const steps = [0, 2, 4, 7, 9, 12]
  const freq = BASE * 2 ** ((steps[code % steps.length] + (Math.random() - 0.5)) / 12)
  const formant = VOWELS[c] ?? 1200 + (code % 5) * 150

  const t = ctx.currentTime
  const osc = ctx.createOscillator()
  osc.type = 'square'
  osc.frequency.setValueAtTime(freq * 1.06, t)
  osc.frequency.exponentialRampToValueAtTime(freq * 0.94, t + 0.07) // a slight droop, like a syllable

  const filter = ctx.createBiquadFilter()
  filter.type = 'bandpass'
  filter.frequency.value = formant
  filter.Q.value = 2.5

  const gain = ctx.createGain()
  gain.gain.setValueAtTime(0.0001, t)
  gain.gain.exponentialRampToValueAtTime(0.18, t + 0.008)
  gain.gain.exponentialRampToValueAtTime(0.0001, t + 0.075)

  osc.connect(filter).connect(gain).connect(ctx.destination)
  osc.start(t)
  osc.stop(t + 0.09)
}

const KEY = 'chat-voice'

/** Whether the voice is on, on this device (off by default). */
export function voiceSaved(): boolean {
  try {
    return localStorage.getItem(KEY) === 'on'
  } catch {
    return false
  }
}

export function saveVoice(on: boolean): void {
  try {
    localStorage.setItem(KEY, on ? 'on' : 'off')
  } catch {
    // private mode: it just won't be remembered
  }
}
