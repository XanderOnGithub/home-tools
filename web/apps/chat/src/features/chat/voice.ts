// The chat's babble voice (an option, off by default): every letter of a
// reply is a short, soft vowel sound, so the chat "talks" in a made-up,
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

// Each letter is "said" as a vowel: its own vowel, or the one in its
// name (b = "bee", k = "kay", q = "cue"), so a reply sounds like soft
// vowely mumbling rather than clicks. Two formants per vowel (Hz) shape
// a mouth: "a" open, "i" thin, "o" and "u" round.
const FORMANTS: Record<string, [number, number]> = {
  a: [800, 1200],
  e: [450, 1900],
  i: [320, 2300],
  o: [480, 850],
  u: [340, 750],
}
const SAYS: Record<string, string> = {
  a: 'a', e: 'e', i: 'i', o: 'o', u: 'u', y: 'i',
  b: 'e', c: 'e', d: 'e', g: 'e', p: 'e', t: 'e', v: 'e', z: 'e',
  f: 'e', l: 'e', m: 'e', n: 'e', s: 'e', x: 'e',
  h: 'a', j: 'a', k: 'a', r: 'a',
  q: 'u', w: 'u',
}

const BASE = 360 // the chat's voice: a little high, friendly
const SCALE = [0, 2, 4, 7, 9, 12] // pentatonic: any run of notes sounds sing-song

/** One syllable for ch; spaces and punctuation are silent (the pause is the caller's). */
export function blip(ch: string): void {
  if (!ctx || ctx.state !== 'running') return
  const c = ch.toLowerCase()
  if (!/[a-z0-9]/.test(c)) return
  const code = c.charCodeAt(0)
  const vowel = SAYS[c] ?? 'a'
  const [f1, f2] = FORMANTS[vowel]
  // A note per letter, a little random so words don't repeat exactly.
  const step = SCALE[code % SCALE.length] + (Math.random() - 0.5) * 1.5
  const freq = BASE * 2 ** (step / 12)

  const t = ctx.currentTime
  const len = 0.12 // longer than the gap between letters: they overlap, so it flows
  const out = ctx.createGain()
  out.gain.setValueAtTime(0.0001, t)
  out.gain.exponentialRampToValueAtTime(0.16, t + 0.02) // soft start, no click
  out.gain.setTargetAtTime(0.0001, t + 0.05, 0.03) // and a soft tail
  out.connect(ctx.destination)

  // The voice: a triangle (warm, a few overtones for the formants to
  // shape) with a sine an octave down for body. Each syllable bloops up
  // into its note and sags a touch at the end, which is the "bubbly" part.
  const voices: OscillatorNode[] = []
  for (const [type, mult, level] of [['triangle', 1, 0.9], ['sine', 0.5, 0.5]] as const) {
    const osc = ctx.createOscillator()
    osc.type = type
    const f = freq * mult
    osc.frequency.setValueAtTime(f * 0.82, t)
    osc.frequency.exponentialRampToValueAtTime(f * 1.04, t + 0.035)
    osc.frequency.exponentialRampToValueAtTime(f * 0.97, t + len)
    const g = ctx.createGain()
    g.gain.value = level
    osc.connect(g)
    voices.push(osc)

    // Two gentle formant peaks over a quieter dry signal.
    for (const [freqHz, q, amount] of [[f1, 4, 1], [f2, 6, 0.5]] as const) {
      const bp = ctx.createBiquadFilter()
      bp.type = 'bandpass'
      bp.frequency.value = freqHz
      bp.Q.value = q
      const bg = ctx.createGain()
      bg.gain.value = amount * 1.6
      g.connect(bp).connect(bg).connect(out)
    }
    const dry = ctx.createGain()
    dry.gain.value = 0.35
    g.connect(dry).connect(out)
  }
  for (const osc of voices) {
    osc.start(t)
    osc.stop(t + len + 0.1)
  }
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
