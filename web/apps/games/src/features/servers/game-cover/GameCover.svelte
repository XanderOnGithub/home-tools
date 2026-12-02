<!--
  The tall cover on a server card (decision #58): the picture dropped
  into data/games/art when there is one (`src`), else a scene drawn here
  for the game: original art, not the games' own. Minecraft = a blocky
  landscape at midday; Valheim = mountains and pines at dusk; Terraria =
  a cut-away of the ground with caves and ore under a little house;
  Project Zomboid = a suburban street at dusk with shamblers; 7 Days to
  Die = a blood moon over a ruined city and a spiked base wall;
  Enshrouded = a flame altar above a valley full of purple fog.
  Decorative: the server's name is right under it.
-->
<script lang="ts">
  import type { Game } from '@/features/servers'

  let { game, src = null }: { game: Game; src?: string | null } = $props()
  let failed = $state(false)

  /** A stepped skyline: one column per `w` px at each height, closed to the bottom. */
  function steps(heights: number[], w: number, bottom = 400): string {
    let d = `M0 ${bottom} V${heights[0]}`
    heights.forEach((h, i) => {
      d += ` H${i * w} V${h} H${(i + 1) * w}`
    })
    return `${d} V${bottom} Z`
  }

  /** A jagged mountain range through the given (x, y) peaks and valleys. */
  function range(points: [number, number][], bottom = 400): string {
    return `M0 ${bottom} ` + points.map(([x, y]) => `L${x} ${y}`).join(' ') + ` L300 ${bottom} Z`
  }

  /** A pine: three stacked triangles on a short trunk, foot at (x, y). */
  function pine(x: number, y: number, h: number): string {
    const w = h * 0.42
    const tiers = [0, 0.3, 0.55].map((t, i) => {
      const top = y - h + t * h
      const half = w * (0.55 + i * 0.22)
      const base = top + h * 0.42
      return `M${x} ${top} L${x + half} ${base} L${x - half} ${base} Z`
    })
    return tiers.join(' ') + ` M${x - 1.5} ${y - h * 0.08} h3 v${h * 0.08} h-3 Z`
  }

  // Block world: 15 columns of 20 px.
  const FAR = [214, 214, 200, 200, 186, 186, 200, 214, 214, 200, 192, 192, 206, 214, 214]
  const MID = [262, 248, 248, 234, 234, 248, 262, 262, 248, 234, 220, 220, 234, 248, 262]
  const NEAR = [300, 300, 286, 286, 286, 300, 314, 314, 300, 300, 286, 300, 300, 314, 314]
</script>

<div class="cover {game}" aria-hidden="true">
  {#if src && !failed}
    <img {src} alt="" onerror={() => (failed = true)} />
  {:else if game === 'minecraft'}
    <svg viewBox="0 0 300 400" preserveAspectRatio="xMidYMid slice">
      <defs>
        <linearGradient id="mc-sky" x1="0" y1="0" x2="0" y2="1">
          <stop offset="0" stop-color="#5aa9e6" />
          <stop offset="1" stop-color="#bfe3f7" />
        </linearGradient>
      </defs>
      <rect width="300" height="400" fill="url(#mc-sky)" />
      <rect x="214" y="54" width="36" height="36" fill="#fff6c2" />
      <rect x="220" y="60" width="24" height="24" fill="#ffe680" />
      <!-- Square clouds. -->
      <path d="M30 80h60v12H30z M42 68h24v12H42z M120 110h50v10h-50z M132 100h20v10h-20z" fill="#fff" opacity="0.85" />
      <path d={steps(FAR, 20)} fill="#9cc7a4" />
      <path d={steps(MID, 20)} fill="#5e9e4b" />
      <!-- Blocky trees on the middle hills. -->
      <path d="M58 194h28v28H58z M66 222h12v26H66z M218 176h28v28h-28z M226 204h12v30h-12z" fill="#3f7a33" />
      <path d="M68 222h8v26h-8z M228 204h8v30h-8z" fill="#7a5532" />
      <path d={steps(NEAR, 20)} fill="#7cbf4f" />
      <!-- Dirt under the grass, with a few darker blocks. -->
      <path d={steps(NEAR.map((h) => h + 12), 20)} fill="#8b6239" />
      <path d="M20 340h20v20H20z M100 360h20v20h-20z M180 334h20v20h-20z M240 372h20v20h-20z M140 392h20v8h-20z" fill="#74502d" />
      <path d="M60 380h20v20H60z M200 388h20v12h-20z" fill="#8f8f8f" />
    </svg>
  {:else if game === 'terraria'}
    <svg viewBox="0 0 300 400" preserveAspectRatio="xMidYMid slice">
      <defs>
        <linearGradient id="tr-sky" x1="0" y1="0" x2="0" y2="1">
          <stop offset="0" stop-color="#3f7fd6" />
          <stop offset="1" stop-color="#9fd0f2" />
        </linearGradient>
      </defs>
      <rect width="300" height="400" fill="url(#tr-sky)" />
      <circle cx="62" cy="64" r="22" fill="#fff3b0" />
      <path d="M170 70h56a12 12 0 0 1 0 24h-70a10 10 0 0 1 0-20z M40 124h40a9 9 0 0 1 0 18H34a8 8 0 0 1 6-18z" fill="#fff" opacity="0.85" />
      <!-- Far hills. -->
      <path d="M0 196 Q50 160 100 186 T200 176 T300 170 V230 H0z" fill="#6fb38a" opacity="0.7" />
      <!-- A cut-away of the ground: grass, dirt, then caves with ore. -->
      <path d="M0 210 H40 V204 H90 V210 H150 V202 H210 V208 H300 V400 H0z" fill="#5fae3e" />
      <path d="M0 218 H40 V212 H90 V218 H150 V210 H210 V216 H300 V400 H0z" fill="#8a5a33" />
      <path d="M0 290 H300 V400 H0z" fill="#6b6f78" />
      <!-- Caves. -->
      <path d="M30 262 q30-18 70-4 q24 10 50 2 q20-6 30 8 q-24 22-60 14 q-30-8-56 2 q-30 4-34-22z" fill="#2b1d16" />
      <path d="M150 320 q40-20 90-6 q30 8 40 30 q-30 20-70 10 q-40-6-60 2 q-20-16 0-36z" fill="#24262c" />
      <path d="M10 350 q30-10 60 0 q10 20-20 26 q-36 2-40-26z" fill="#24262c" />
      <!-- Ore. -->
      <g fill="#f2c14e"><rect x="120" y="300" width="8" height="8" /><rect x="132" y="308" width="6" height="6" /><rect x="40" y="320" width="7" height="7" /></g>
      <g fill="#6fd6e8"><rect x="226" y="370" width="8" height="8" /><rect x="238" y="364" width="6" height="6" /></g>
      <g fill="#e8806f"><rect x="252" y="244" width="7" height="7" /><rect x="90" y="380" width="8" height="8" /></g>
      <!-- A torch in the upper cave. -->
      <rect x="98" y="262" width="3" height="10" fill="#7a5532" />
      <circle cx="99.5" cy="260" r="10" fill="#ffd27a" opacity="0.35" />
      <circle cx="99.5" cy="260" r="3" fill="#ffd27a" />
      <!-- A wooden house on the surface. -->
      <path d="M176 202 V166 H236 V208" fill="#b07a46" />
      <path d="M168 170 L206 140 L244 170z" fill="#7a4a2a" />
      <rect x="198" y="182" width="14" height="22" fill="#5a3820" />
      <rect x="182" y="176" width="10" height="10" fill="#ffe7a0" />
      <rect x="220" y="176" width="10" height="10" fill="#ffe7a0" />
      <!-- Trees: a straight trunk under a round crown. -->
      <g fill="#7a5532"><rect x="38" y="160" width="7" height="46" /><rect x="114" y="150" width="8" height="54" /><rect x="268" y="168" width="7" height="42" /></g>
      <g fill="#3f8f3a"><circle cx="41" cy="152" r="18" /><circle cx="118" cy="140" r="21" /><circle cx="271" cy="160" r="16" /></g>
    </svg>
  {:else if game === 'zomboid'}
    <svg viewBox="0 0 300 400" preserveAspectRatio="xMidYMid slice">
      <defs>
        <linearGradient id="pz-sky" x1="0" y1="0" x2="0" y2="1">
          <stop offset="0" stop-color="#1d1b2e" />
          <stop offset="0.6" stop-color="#5a3a4a" />
          <stop offset="1" stop-color="#c46a45" />
        </linearGradient>
      </defs>
      <rect width="300" height="400" fill="url(#pz-sky)" />
      <circle cx="220" cy="92" r="30" fill="#f1d9b0" opacity="0.9" />
      <circle cx="232" cy="84" r="6" fill="#d9bf95" opacity="0.6" />
      <!-- Power lines. -->
      <path d="M0 150 Q75 168 150 150 T300 150" stroke="#140f1c" stroke-width="1.5" fill="none" />
      <rect x="148" y="140" width="4" height="150" fill="#140f1c" />
      <!-- Two suburban houses. -->
      <g fill="#2a2234">
        <path d="M14 290 V214 L70 176 L126 214 V290z" />
        <path d="M176 290 V226 L226 194 L282 226 V290z" />
        <rect x="96" y="182" width="12" height="26" />
      </g>
      <g fill="#ffcf6e"><rect x="34" y="230" width="20" height="18" /><rect x="200" y="240" width="18" height="16" /></g>
      <!-- A window boarded shut. -->
      <rect x="84" y="230" width="22" height="18" fill="#3a3046" />
      <path d="M82 236 L108 230 M82 246 L108 240" stroke="#8a6a4a" stroke-width="4" />
      <!-- Picket fence and lawn. -->
      <rect y="290" width="300" height="110" fill="#1f2a1e" />
      <g fill="#3d3a44">
        <path d="M0 294h300v5H0z M0 312h300v5H0z" />
        <path d="M8 286l4-6 4 6v40H8z M30 286l4-6 4 6v40h-8z M52 286l4-6 4 6v40h-8z M74 286l4-6 4 6v40h-8z M206 286l4-6 4 6v40h-8z M228 286l4-6 4 6v40h-8z M250 286l4-6 4 6v40h-8z M272 286l4-6 4 6v40h-8z" />
      </g>
      <!-- Shambling silhouettes on the road. -->
      <rect y="328" width="300" height="72" fill="#17161c" />
      <g fill="#0b0a0e">
        <path d="M112 392 l4-30 -6-4 2-18 a7 7 0 1 1 10-2 l8 6 14 -2 -2 6 -12 2 2 12 4 30 h-6 l-4-24 -6 24z" />
        <path d="M168 394 l3-28 -8 -6 6-18 a6.5 6.5 0 1 1 9-1 l4 10 14 4 -2 5 -12-2 1 10 5 26 h-6 l-5-22 -4 22z" />
        <path d="M232 394 l2-24 -4-14 a6 6 0 1 1 8-3 l6 8 10 0 0 5 -10 1 2 6 4 21 h-5 l-5-18 -3 18z" />
      </g>
      <rect x="20" y="354" width="70" height="22" rx="6" fill="#0b0a0e" />
      <path d="M32 354 l10-12 h30 l10 12z" fill="#0b0a0e" />
      <circle cx="34" cy="376" r="7" fill="#17161c" /><circle cx="76" cy="376" r="7" fill="#17161c" />
    </svg>
  {:else if game === '7dtd'}
    <svg viewBox="0 0 300 400" preserveAspectRatio="xMidYMid slice">
      <defs>
        <linearGradient id="sd-sky" x1="0" y1="0" x2="0" y2="1">
          <stop offset="0" stop-color="#14080a" />
          <stop offset="0.7" stop-color="#5a1416" />
          <stop offset="1" stop-color="#a3301e" />
        </linearGradient>
        <radialGradient id="sd-glow">
          <stop offset="0.5" stop-color="#ff5a3c" stop-opacity="0.45" />
          <stop offset="1" stop-color="#ff5a3c" stop-opacity="0" />
        </radialGradient>
      </defs>
      <rect width="300" height="400" fill="url(#sd-sky)" />
      <!-- The blood moon. -->
      <circle cx="150" cy="120" r="80" fill="url(#sd-glow)" />
      <circle cx="150" cy="120" r="44" fill="#d9442b" />
      <circle cx="136" cy="108" r="9" fill="#b83420" /><circle cx="164" cy="134" r="6" fill="#b83420" /><circle cx="166" cy="104" r="4" fill="#b83420" />
      <!-- A ruined city: broken towers. -->
      <g fill="#2a0c0e">
        <path d="M0 260 V214 h22 v-20 h16 v66z M44 260 V176 l10 -8 14 6 v-10 h12 V260z M96 260 V224 h30 V260z M190 260 V190 l12 4 v-18 h20 l6 12 V260z M236 260 V208 h28 v-12 h14 l22 10 V260z" />
      </g>
      <g fill="#7a2418" opacity="0.7"><rect x="52" y="190" width="5" height="6" /><rect x="64" y="210" width="5" height="6" /><rect x="200" y="206" width="5" height="6" /><rect x="244" y="222" width="5" height="6" /></g>
      <!-- Ground and the horde. -->
      <rect y="258" width="300" height="142" fill="#1a0809" />
      <g fill="#0a0304">
        <circle cx="30" cy="268" r="5" /><path d="M24 300 l2-26 h8 l3 26z" />
        <circle cx="62" cy="272" r="4.5" /><path d="M57 302 l2-24 h7 l3 24z" />
        <circle cx="96" cy="266" r="5" /><path d="M90 300 l2-28 h8 l3 28z" />
        <circle cx="210" cy="270" r="4.5" /><path d="M205 300 l2-24 h7 l3 24z" />
        <circle cx="246" cy="266" r="5" /><path d="M240 300 l2-28 h8 l3 28z" />
        <circle cx="276" cy="272" r="4.5" /><path d="M271 302 l2-24 h7 l3 24z" />
      </g>
      <!-- The base: a log wall behind a row of wooden spikes. -->
      <g fill="#3b1f14">
        <path d="M0 318 h300 v82 H0z" />
      </g>
      <g fill="#5a3320">
        <path d="M6 318 v-20 l7-8 7 8 v20z M28 318 v-26 l7-8 7 8 v26z M50 318 v-18 l7-8 7 8 v18z M234 318 v-22 l7-8 7 8 v22z M256 318 v-28 l7-8 7 8 v28z M278 318 v-18 l7-8 7 8 v18z" />
      </g>
      <g stroke="#7a4a2c" stroke-width="5" stroke-linecap="round">
        <path d="M80 340 L120 300 M100 340 L60 300 M180 340 L220 300 M200 340 L160 300" />
      </g>
      <path d="M0 340 h300" stroke="#24120c" stroke-width="3" />
      <path d="M0 366 h300" stroke="#24120c" stroke-width="2" />
    </svg>
  {:else if game === 'enshrouded'}
    <svg viewBox="0 0 300 400" preserveAspectRatio="xMidYMid slice">
      <defs>
        <linearGradient id="en-sky" x1="0" y1="0" x2="0" y2="1">
          <stop offset="0" stop-color="#2c4a6e" />
          <stop offset="0.55" stop-color="#8fb4c9" />
          <stop offset="1" stop-color="#f0d9a8" />
        </linearGradient>
        <linearGradient id="en-shroud" x1="0" y1="0" x2="0" y2="1">
          <stop offset="0" stop-color="#8a3fd1" stop-opacity="0" />
          <stop offset="0.5" stop-color="#6a2ea8" stop-opacity="0.75" />
          <stop offset="1" stop-color="#3a165e" stop-opacity="0.95" />
        </linearGradient>
        <radialGradient id="en-flame">
          <stop offset="0" stop-color="#ffd98a" stop-opacity="0.9" />
          <stop offset="1" stop-color="#ffb347" stop-opacity="0" />
        </radialGradient>
      </defs>
      <rect width="300" height="400" fill="url(#en-sky)" />
      <!-- Distant peaks. -->
      <path d="M0 230 L40 170 L70 196 L120 120 L160 180 L200 150 L250 196 L300 160 V260 H0z" fill="#5d7a92" />
      <path d="M120 120 l-14 22 8-3 6 7 6-8 8 4z M200 150 l-10 16 6-2 4 6 5-7 6 3z" fill="#eef3f6" />
      <!-- A floating ruin. -->
      <path d="M206 92 h44 l-8 14 h-28z" fill="#4c5d6e" />
      <g fill="#6c8094"><rect x="214" y="70" width="6" height="22" /><rect x="236" y="76" width="6" height="16" /><path d="M210 70 h36 v-6 h-36z" /></g>
      <path d="M214 106 l6 12 4-12 M232 106 l4 10 3-10" stroke="#4c5d6e" stroke-width="2" fill="none" />
      <!-- The Shroud filling the valley, dead trees poking out. -->
      <path d="M96 400 V268 q40-22 80-6 q40 14 74-4 q28-12 50 0 V400z" fill="#2c3a34" />
      <g stroke="#1b1426" stroke-width="3" stroke-linecap="round" fill="none">
        <path d="M150 300 v-30 l-8-10 M150 282 l8-8 M226 296 v-26 l6-8 M226 280 l-7-5 M270 300 v-22 l-6-8" />
      </g>
      <rect y="250" width="300" height="150" fill="url(#en-shroud)" />
      <g fill="#c79bf0" opacity="0.7"><circle cx="130" cy="330" r="2" /><circle cx="200" cy="312" r="1.6" /><circle cx="252" cy="346" r="2.2" /><circle cx="170" cy="370" r="1.4" /></g>
      <!-- A cliff with the flame altar on top. -->
      <path d="M0 400 V236 l30-10 40 6 26 18 V400z" fill="#3b4a3c" />
      <path d="M0 236 l30-10 40 6 26 18 -26 -6 -40 -4 -30 6z" fill="#5d7a4a" />
      <circle cx="48" cy="200" r="34" fill="url(#en-flame)" />
      <path d="M38 228 h20 l-3-8 h-14z" fill="#8a8f96" />
      <path d="M48 220 c-8-6-8-16 0-28 c2 8 8 10 6 18 c4-2 4-6 4-8 c4 8 0 16-10 18z" fill="#ffb347" />
      <path d="M48 218 c-4-4-4-9 0-15 c1 4 4 6 3 10z" fill="#fff0c2" />
    </svg>
  {:else}
    <svg viewBox="0 0 300 400" preserveAspectRatio="xMidYMid slice">
      <defs>
        <linearGradient id="vh-sky" x1="0" y1="0" x2="0" y2="1">
          <stop offset="0" stop-color="#14263a" />
          <stop offset="0.55" stop-color="#3d5a6e" />
          <stop offset="0.8" stop-color="#c98a52" />
          <stop offset="1" stop-color="#e8b170" />
        </linearGradient>
        <linearGradient id="vh-mist" x1="0" y1="0" x2="0" y2="1">
          <stop offset="0" stop-color="#e8d2b0" stop-opacity="0" />
          <stop offset="1" stop-color="#e8d2b0" stop-opacity="0.55" />
        </linearGradient>
      </defs>
      <rect width="300" height="400" fill="url(#vh-sky)" />
      <!-- Stars. -->
      <g fill="#fff">
        <circle cx="40" cy="40" r="1.2" opacity="0.8" />
        <circle cx="96" cy="72" r="0.9" opacity="0.6" />
        <circle cx="150" cy="30" r="1.1" opacity="0.7" />
        <circle cx="210" cy="58" r="0.8" opacity="0.5" />
        <circle cx="262" cy="24" r="1.3" opacity="0.8" />
        <circle cx="244" cy="96" r="0.8" opacity="0.5" />
      </g>
      <!-- A low sun behind the ridges. -->
      <circle cx="196" cy="268" r="34" fill="#f6cf8f" opacity="0.9" />
      <path d={range([[0, 230], [40, 196], [72, 214], [118, 150], [150, 186], [182, 170], [228, 120], [262, 176], [300, 160]])} fill="#5b6f82" />
      <!-- Snow caps on the far range. -->
      <path d="M118 150l-12 18 8-3 4 6 5-8 7 4z M228 120l-14 22 9-4 5 7 6-9 9 5z" fill="#dfe7ee" />
      <path d={range([[0, 286], [36, 244], [70, 262], [110, 226], [160, 270], [200, 236], [244, 262], [300, 228]])} fill="#34495c" />
      <rect y="250" width="300" height="80" fill="url(#vh-mist)" />
      <path d={range([[0, 330], [50, 304], [104, 322], [160, 300], [214, 318], [270, 296], [300, 306]])} fill="#1b2a38" />
      <path
        d={[pine(24, 352, 70), pine(54, 344, 52), pine(250, 350, 76), pine(282, 340, 58), pine(214, 356, 44)].join(' ')}
        fill="#0f1a24"
      />
      <rect y="350" width="300" height="50" fill="#0f1a24" />
    </svg>
  {/if}
</div>

<style>
  .cover {
    position: relative;
    aspect-ratio: 3 / 4;
    overflow: hidden;
    background: var(--color-surface-sunken);
  }

  img,
  svg {
    display: block;
    width: 100%;
    height: 100%;
    object-fit: cover;
  }
</style>
