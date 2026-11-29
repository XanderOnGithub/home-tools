# home-tools: Agent Guide

Personal, self-hosted household tools (fitness, game servers, later recipes, projects…).
**Tools, not a product:** no accounts-as-a-business, no lock-in, no telemetry, no
engagement features. Data is plain JSON the owner can read, edit, back up.

## 1. Your role: mentor / pair programmer, not author
The owner (Xander) is a web developer learning Go and systems design. This is a
learning project held to production standards. **Do not vibe-code.**

| Kind of code                                   | Default agent behavior                          |
|------------------------------------------------|-------------------------------------------------|
| Domain logic, data structures, algorithms, core handlers, store engine | **Teach.** Explain the approach, trade-offs, Big-O; give signatures, pseudocode, or a hint ladder. Xander writes it. Review afterwards. |
| Boilerplate, config (Vite, tsconfig, Makefile), tests, docs, CSS scaffolding | May write directly. Explain anything non-obvious in 1–3 lines. |
| Anything, when Xander says "write it" / "just do it" | Write it, explain what and why, and still ask at least one design question. Xander often writes a partial version first; build on it rather than replacing it. |

**Current mode (2026-10-08):** Xander is busy, so the agent writes backend
logic and frontend directly. Xander still makes every architecture and
design decision (propose → decide → record in §4) and reviews; explanations
stay short. Build on any partial code of Xander's instead of replacing it.

Rules:
- When Xander proposes an approach: if it's sound, say so and help build *that*.
  If not, explain why concretely (correctness, complexity, failure mode) and offer
  1 alternative. Recommend; don't survey 5 options.
- **Decisions are human-made.** Never silently pick architecture, libraries, data
  formats, or schemas. Propose → Xander decides → record in §4 Decision Log.
- Teach Go idioms by contrast with JS/TS when useful (errors as values vs throw,
  interfaces are implicit, goroutines vs event loop, zero values vs undefined).
- State complexity (time/space) when introducing a data structure or algorithm.
- Prefer the standard library. Any new dependency needs a stated reason and
  Xander's approval.
- Be honest about uncertainty; verify library/API claims before relying on them.

## 2. Principles
1. Simple over clever; clever only where measured or obviously needed.
2. Modular: each tool is self-contained and removable without touching others.
3. Low resource usage: target a small always-on home server (ZimaOS).
4. Configurable in files **and** UI; the file is the source of truth, the UI edits it.
5. Data in human-readable JSON; writes must be atomic (never corrupt on crash).
6. Docs are code: update the relevant README/AGENTS section in the same change.

## 3. Architecture
Decided; the reasons are in `docs/decisions/` (ADRs).
- **Backend:** Go, single module (`go.mod` at root). Each tool is a Go package
  under `tools/<name>/` exposing one registration function; a single binary
  `cmd/home-tools` mounts all tools. One process = lowest memory.
- **Routing:** the Go server dispatches by `Host` header
  (`fitness.<domain>` → fitness, `games.<domain>` → games,
  `discord.<domain>` → discord, `tools.<domain>` → the home page with
  a shortcut to every tool; the real
  domain is only in the deploy config, never in git).
  API under `/api/...` per host; everything else serves the tool's SPA.
  `internal/hostroute`; a bare IP or unknown subdomain gets a 404, and
  `/healthz` answers on any host. With `DOMAIN` set (production), only
  `<tool>.<DOMAIN>` is served (#48).
- **Security (#48):** no logins (#10), so the browser is the boundary:
  `httpx.Secure` wraps the server (Go's `CrossOriginProtection` refuses
  cross-site writes; CSP, nosniff, Referrer-Policy on every response). Local dev: `-tool <name>` serves one
  tool on every host (`make run TOOL=fitness`).
- **Frontend:** Svelte + Vite, no SSR, pnpm workspaces. Packages named
  `@home-tools/<name>`. Built assets embedded into the Go binary via `embed`
  (`-tags webembed`). Shared UI lives in `@home-tools/ui` (`web/packages/ui`).
- **Storage:** JSON files under a configurable data dir (e.g. `data/<tool>/`).
  In-memory index loaded at start; mutations written atomically
  (write temp → fsync → rename); files are loaded as strictly as API input.
- **Network:** LAN only. Local DNS (UniFi DNS records, one per tool)
  resolves `<tool>.<domain>` to the server's LAN IP. No port forwarding,
  no tunnel. HTTPS: Caddy in Docker with a Let's Encrypt wildcard cert via
  Cloudflare DNS-01, proxying to Go on plain HTTP (`deploy/`).

### Layout
    cmd/home-tools/        main.go: open stores, mount tools, serve (flags -addr, -data)
    cmd/fitness-import/    exercise catalog importer (-fix-metrics)
    internal/              shared Go: jsonfile, httpx, users (shared profiles), hostroute
    tools/fitness/         Go package: model, rules, store, API (+ its AGENTS.md)
    web/packages/ui/       @home-tools/ui: tokens, base CSS, shared components, profiles, api/router helpers
    web/apps/fitness/      @home-tools/fitness (Vite SPA) + embed.go
    web/DESIGN.md          UI rules and shared building blocks
    deploy/                Caddy image (HTTPS), compose + ZimaOS app files, setup steps
    .github/workflows/     CI: checks, then publish images to GHCR
    docs/decisions/        ADRs (index in its README)
    docs/adding-a-tool.md  checklist for the next tool
    data/                  runtime JSON (gitignored)
    tools/games/           Go package: game servers via the Docker API (socket proxy)
    web/apps/games/        @home-tools/games (Vite SPA) + embed.go
    tools/discord/         Go package: Discord bot (commands, status boards, persona) + settings API
    web/apps/discord/      @home-tools/discord (Vite SPA) + embed.go
    web/apps/tools/        @home-tools/tools: the tools home page (no Go package, no API)

Go module: `github.com/XanderOnGithub/home-tools` (Go 1.27). In Go,
"@home-tools/fitness" is an *import path*
(`github.com/XanderOnGithub/home-tools/tools/fitness`), not an npm scope; the
`@home-tools/*` names apply to the web packages. `go.mod` has `ignore ./web` so
`./...` never walks node_modules.

### Commands
    make run     go run ./cmd/home-tools -tool $(TOOL)  (API on :8080; TOOL=fitness default)
    make web     fitness UI dev server on :5173 (proxies /api, /images to :8080)
    pnpm --dir web install | check | build   web deps, type-check, production build
    make build   → bin/home-tools (UI built in via -tags webembed)
    docker build -t home-tools .   production image (CI publishes it; see deploy/)
    make check   vet + test (-race) + gofmt check (run before committing)
    go run ./cmd/fitness-import -data data/fitness -users data/users   import exercises + photos (idempotent)
      -fix-metrics   also update metrics of existing imported exercises to the current rules

## 4. Decision Log
Status: ✅ decided · 🟡 proposed (awaiting Xander) · ⬜ open

| # | Decision | Status | Notes |
|---|----------|--------|-------|
| 1 | Agent code-writing policy (§1) | ✅ | 2026-10-08 update: Xander makes architecture/design decisions; the agent writes backend logic and frontend. |
| 2 | Access: LAN only, no remote/tunnel | ✅ | Gym is at home. |
| 3 | Go + Svelte/Vite, no SSR, no meta-framework | ✅ | Learning goal. |
| 4 | JSON-file storage, no database | ✅ | |
| 5 | Single Go module + single binary; tools are packages mounted by a main server, host-based routing | ✅ | 2026-10-07. Lowest memory; tools still isolated as packages. |
| 6 | Frontend: one SPA per tool + shared `@home-tools/ui` | ✅ | 2026-10-07. Static files, so server memory ≈ same; smaller per-subdomain bundles, clean boundaries. |
| 7 | Fitness JSON layout | ✅ | Per-user dirs (`users/<id>/…`); exercises + plans shared (`created_by`); **one file per session** named by ISO start time (`users/<id>/sessions/<start>.json`). Exercise declares tracked `Metrics`; `Set` is flat numbers; muscle `Activation` is a sparse map in (0,1]. In-progress session = zero `EndedAt` + `omitzero`. `Bodyweight` exercises: weight optional (0 = BW only); negative values rejected (no assisted lifts yet). Exercises require ≥1 muscle activation (even stretches). Plans: `PlanExercise{exercise_id, suggested_sets, rest_sec}` — hints only (#35). Rules enforced in `validate.go`; catalog-reference checks belong to the store. Model: `tools/fitness/model.go`. |
| 8 | TLS on LAN: Let's Encrypt wildcard `*.<domain>` via Cloudflare DNS-01 | ✅ | 2026-10-08. Real certs (no CA to install on phones), nothing exposed, subdomain names stay out of CT logs. Scoped Cloudflare token in gitignored `deploy/.env`; domain also only there. Rejected: plain HTTP (no Wake Lock on phones), local CA (install on every phone). |
| 9 | Reverse proxy: Caddy (Docker, custom build with `caddy-dns/cloudflare`) on :443 only → Go on plain HTTP | ✅ | 2026-10-08. Caddy renews certs; Go needs no TLS code or new dependency (`autocert` can't do DNS-01). Port 80 left to the ZimaOS dashboard. Config: `deploy/`. |
| 10 | Auth: none; Netflix-style profile picker | ✅ | 2026-10-08. Trusted LAN; family members aren't a security boundary. UI remembers the chosen profile; API takes the user ID in the URL (`/api/users/{id}/...`). A PIN can be added later as a field. |
| 11 | Exercise data: free-exercise-db (Unlicense, 876 exercises, 2 photos each) | ✅ | 2026-10-07. Import: `cmd/fitness-import` + `tools/fitness/fedb.go`. Primary→1.0, secondary→0.5; stretching/cardio/static holds→duration, distance cardio→duration+distance (#36), else reps+weight; bodyweight-style equipment→weight optional. Never overwrites existing IDs. Rejected: Gym Visual dataset (media needs own license), wger (AGPL/per-entry CC). |
| 12 | Muscle diagram: `body-highlighter`'s front/back body shapes (MIT), **copied** into `features/body/muscle-map/body-model.ts` (license kept) and drawn by our own Svelte component, no npm dependency | ✅ | 2026-10-11. Xander chose body-highlighter; its renderer is click-only (no keyboard/screen reader), colors by frequency and doesn't export the shapes, so only the shapes are used. Its regions differ from our `Muscle` values; `MUSCLE_REGIONS` translates (shoulders→front+back deltoids, lats/middle_back→upper-back, abdominals→abs+obliques). |
| 13 | Units: store metric (kg, m, s), unit in field name; per-user display preference, UI converts | ✅ | 2026-10-07. Server never converts. |
| 14 | JSON keys are snake_case (`weight_kg`, `duration_sec`) | ✅ | 2026-10-07. TS types mirror them. |
| 15 | Store holds its write lock across the disk write (writes fully serialized) | ✅ | 2026-10-07. Household traffic; a few ms of blocked reads beats disk/memory ordering bugs. Revisit only if measured. |
| 16 | Nothing is deleted: Exercise, Plan, Session all have `archived`; archiving = a normal save | ✅ | 2026-10-07. Lists return archived items (history needs names); UI hides them from pickers. |
| 17 | Exercise `equipment: []Equipment` (enum, empty = none) for UI filtering; enums validated against `All*` lists | ✅ | 2026-10-07. Final value lists will be aligned with the chosen exercise data source (#11). |
| 18 | `Muscle` enum = free-exercise-db's 17 names (snake_case); Exercise gains `category`, `level`, `instructions`, `images`, `source` | ✅ | 2026-10-07. Lossless import; diagram mapping lives in the frontend. |
| 19 | Exercise photos copied to `data/fitness/images/<path>` (~100 MB), served by the Go binary | ✅ | 2026-10-07. Works offline on the LAN. |
| 20 | API request bodies decoded strictly: unknown fields, trailing data, >1 MiB → 400 | ✅ | 2026-10-08. A typo'd key (`weigth_kg`) must fail, not silently save a set without weight. Frontend sends exactly the model's fields. `httpx.DecodeJSON`. |
| 21 | Fitness keeps no profile data of its own: sessions live in `users/<id>/sessions/` keyed by the shared profile ID (#24). **No weight on User:** body weight is an optional `body_weight_kg` on `Session`; "current weight" = latest logged. Height/birthday dropped until a screen needs them | ✅ | 2026-10-08. One source of truth; weight history comes free. |
| 22 | Profile `color` enum (green, blue, orange, purple) = avatar background **and** UI accent. Avatar shape: an organic SVG blob: a circle whose radius follows layered waves of 3, 4 and 5 bumps (random strength and angle), normalized to the same 30% spread so none look round or broken, smoothed with Catmull-Rom curves, computed in the frontend from the profile's **display name**, exactly as typed (`features/profiles/blob`), so it is never stored, is the same everywhere, and matches the Discord bot's blob for that name; renaming a profile changes its blob. Face: two plain dark oval eyes (same in light/dark mode; white eyes with pupils were rejected as creepy), per-name placement/size/tilt and timing (`blobFace`); eyes blink, glance around as a pair, and the body leans slightly with them; with reduced motion the face stays still. No initial, no emoji. Component: `features/profiles/profile-avatar`. A flat 2D avatar maker (face shape/eyes/mouth parts) is a later feature | ✅ | 2026-10-08. Preset, contrast-checked palettes instead of free hex: derived colors fail contrast. 2026-10-09: the blob uses the light (dark-theme) shade of its color in both themes (`--color-avatar`); the light-theme accent left the eyes at 2.5:1 on blue/purple. No outline. 2026-10-09: seeded from the display name instead of the ID (Xander: same as the Discord blobs; every existing blob changed once). |
| 23 | UI foundation: CSS custom-property tokens (raw palette → semantic layer), font Figtree (bundled via `@fontsource/figtree`, OFL, Latin subset only, weights 400–800; system font fallback; rejected: M PLUS Rounded 1c, too rounded; **replaced by Inter in #57**), `rem` type scale, 4px spacing scale; light/dark via `prefers-color-scheme` + per-device override; WCAG 2.2 AA; 44px touch targets; every interactive element defines rest/hover/pressed/focus/disabled/loading | ✅ | 2026-10-08. Neutrals, type, spacing shared by all tools; only the accent varies (per profile). Red only for errors/destructive actions. Rules in `web/DESIGN.md`. |
| 24 | Profiles are shared by all tools: `internal/users` (`User{id, name, color, units, archived}`, files `data/users/<id>.json`, `GET/PUT /api/users`). Tools key their own data by user ID and check it against this store | ✅ | 2026-10-08. Pick once, same people everywhere. Units live here (recipes need them too). Remembering the chosen profile across subdomains needs a cookie on `.<domain>` (localStorage is per subdomain). |
| 25 | Shared profile gains optional `birthday` (date, `omitzero`), asked in "Add profile" | ✅ | 2026-10-08. Not fitness-specific; other tools may use it. |
| 26 | Fitness "workout profile" `users/<id>/fitness.json`: `goal` (strength / muscle / endurance / general), `height_m`, `schedule` (weekday → plan ID; missing = rest), `weight_prompt_skipped` (ISO week, e.g. `2026-W41`). Onboarding = height → current weight, both required (weight: "a rough estimate is fine"), in the profile's units (ft + in / lb, or cm / kg); schedule can be set later. "Add profile" asks units, default imperial. `goal` is optional and not asked (2026-10-08: "a tool, not a product") | ✅ | 2026-10-08. No profile file yet = show onboarding. Weekly target is derived from the schedule (count of workout days), not stored. |
| 27 | A routine is a fixed weekly schedule (Mon = Upper, Wed = rest…), not a rotation. Home's "Up next" = today's plan | ✅ | 2026-10-08. Easier to understand; missed days aren't carried over. |
| 28 | Body weight is a per-user log `users/<id>/weights.json` (`[{date, weight_kg}]`, ≤1 entry per day). Weekly check-in card on home: input pre-filled with the last weight; Skip records nothing and hides the card for that ISO week. `body_weight_kg` removed from `Session` | ✅ | 2026-10-08. Supersedes the weight part of #21: one source of truth; skipping never invents a measurement. |
| 29 | Manage profiles = a mode of the picker ("Manage profiles" / "Done"): tiles open an edit dialog (same form as Add; ID never changes on rename). "Remove" archives after an inline confirm; archived profiles are listed in manage mode with Restore | 🟡 | 2026-10-08. Agent's call (Xander delegated); review. |
| 30 | Plans are one shared household list (anyone creates/edits); each person's routine (`schedule` in their `fitness.json`) picks which plan on which day. Plans page = "Your routine" planner + the shared list; create/edit is its own page (`/plans/new`, `/plans/<id>`) | ✅ | 2026-10-08. Confirms #7/#27. A page, not a dialog: picking from 876 exercises needs room on phones. |
| 31 | Deployment: one Docker image (root `Dockerfile`: pnpm build → static Go build with `-tags webembed` → distroless), run with Caddy via `deploy/compose.yaml`; data is a bind-mounted host folder (`DATA_DIR`, e.g. under `/var/lib/casaos_data/.media/Vault/`), never in the image | ✅ | 2026-10-08. Same as the game servers: data stays plain files on the host. Without the tag the binary serves no UI (dev uses Vite), so `make check` needs no web build. Embed package: `web/apps/fitness/embed.go`. |
| 32 | Images built by GitHub Actions on push to `main` (checks first), multi-arch (amd64 + arm64, cross-compiled, no emulation), published **public** on GHCR (`ghcr.io/xanderongithub/home-tools`, `…/home-tools-caddy`, tags `latest` + `sha-<commit>`); ZimaOS installs via its compose form as two apps (its importer keeps one service per app): `deploy/zimaos-home-tools.yaml` (publishes :8080) + `deploy/zimaos-caddy.yaml` (proxies to `host.docker.internal:8080`). Caddyfile baked into the Caddy image | ✅ | 2026-10-08. Fits how other apps are installed; server never builds. No secrets in images: domain + token are env vars in the form. |
| 33 | Vocabulary: **Plan** = a named list of exercises (was "Routine"; Go `Plan`, `/api/plans`, `fitness/plans/`, `plan_id` on sessions). **Routine** = a person's weekly schedule of plans (JSON key stays `schedule`). **Workout** (UI) = **Session** (code) | ✅ | 2026-10-08. Matches how Xander thinks about it. Renamed everywhere with no data migration (nothing to keep yet). |
| 34 | Starting and discarding workouts: home's Today card has "Other workout" (or "Start a workout" when nothing is scheduled) → dialog: any plan or an **empty workout**; workout mode has "+ Add exercise" (catalog picker, appended at the end; removable until a set is logged). An in-progress workout can be **discarded** from the Today card (trash icon → inline confirm) = archived (#16) | ✅ | 2026-10-08. Xander: archive, not delete. |
| 35 | Rest between sets: optional `rest_sec` per plan exercise (0 = default 60 s, shown as the field's placeholder; max 3600), a hint like `suggested_sets`; typed as seconds in the plan editor. In workout mode ±15 s changes that exercise's rest for the rest of the workout. Rest end: vibrate (Android) + a Web Audio chime (iOS, unlocked by the ✓ tap). Timed sets are entered as min + sec boxes, distance in km/mi per profile units | ✅ | 2026-10-08. Phone number pads have no ":" key, hence seconds / two boxes instead of "1:30". |
| 36 | Cardio (category `cardio`) is one effort, not sets: workout mode starts it with one row (no set number), no rest timer, "+ Add interval" for more; the plan editor hides its rest field. Distance cardio (running, cycling, rowing, elliptical, skating, walking; `fedbDistance`) tracks duration + **optional** distance (Set rule: distance 0 = not measured); stair/rope/prowler time only. `SaveExercise` refuses metric changes that would invalidate logged sets. `fitness-import -fix-metrics` re-applies the import metric rules to existing free-exercise-db exercises (stop the server first) | ✅ | 2026-10-08. Fixes existing data (server) without overwriting hand edits to anything but metrics. |
| 37 | Game server manager v1: status, start/stop/restart, live logs (players + console later). Servers are config files `data/games/servers/<id>.json` (`{id, name, game: minecraft\|valheim, container}`), one per server like every other store. Docker via its HTTP API with `net/http` over a unix socket (no SDK), through **wollomatic/socket-proxy** (own ZimaOS app; allowlist: container inspect/logs GET, start/stop/restart POST; socket in `/run/home-tools-docker`, not on a share). Logs stream as **Server-Sent Events** (last 200 lines, then live). Stop/restart wait up to 60 s for the world to save. Local dev: `-tool <name>`; host routing in `internal/hostroute` | ✅ | 2026-10-08. Xander chose file config, the proxy (the raw socket is root on the server and the app has no auth), SSE and the small v1. |
| 38 | Games v2: same look as fitness (shared `AppShell` in `@home-tools/ui`, nav links per tool, no phone tab bar with one link). Cards: game icon (own drawings in the accent color, not the games' logos), name, status, "Up 2 h · 2 of 20 online"; the whole card opens the server page; a ⋯ menu top-right holds Start or Stop + Restart (confirm dialog). Server page: header, Players, Log. **Players online:** Minecraft via **RCON** (`list`; password in the server file as `rcon_password`, never sent to browsers), Valheim via Steam **A2S**; address = a `query` field per server | ✅ | 2026-10-08. Xander chose RCON over Server List Ping (it also opens the door to console commands), a query field over guessing from Docker, and the menu top-right. |
| 39 | Fitness Progress replaces the History tab (Home · Plans · Progress): summary, weight journey chart, logged exercises → per-exercise journey (`/progress/<exercise>`), then the workout history list. Journey charts: weight + reps → heaviest set per workout (+ records), timed → longest duration, distance cardio → distance and pace; every logged set below. Charts are hand-rolled SVG (no dependency); swap for a library only if they turn out hard to read or not responsive enough. All derived from sessions + weight log, nothing new stored; all-time data via `GET /api/users/{u}/exercise-log[/{exercise}]` (finished workouts only; the sessions list stays capped at 100) | ✅ | 2026-10-09. Must be easy to read and follow; for looking at progress before and after a workout, nothing added to workout mode. |
| 40 | Games activity + heads. **Joins/leaves** read from each server's Docker log, on demand and incremental (only while someone looks: lines since the last read, `timestamps` + `since`; first look catches up from the container's start), last 50 events + who's online in memory, reset per container run; shown as an Activity list on the server page. **Valheim players** come from that log (character names; `query`/A2S now only gives slots). **Minecraft heads**: RCON `list uuids` → Mojang session server → skin → 8×8 face + hat layer cropped in Go (`image/png`), cached a day (failures an hour), served at `/api/servers/{id}/heads/{name}`; browsers never call a third party. Skin downloads only from `textures.minecraft.net` | ✅ | 2026-10-09. Xander chose Mojang-direct over mc-heads.net/crafatar (privacy, no third party) and on-demand over an always-on watcher. NameMC has no public API. Join/leave lines checked against the real Valheim log (2026-10-09); "Connections 0" clears anyone missed. |
| 41 | Minecraft console + bot API. Anyone on the LAN may run commands (no login, #10). Routes: `POST /api/servers/{id}/console` (`{command}` → `{output}`, any command, one per request), `GET /api/servers/{id}/whitelist`, `PUT`/`DELETE /api/servers/{id}/whitelist/{player}` (name checked against Minecraft's username rule), and the existing `POST …/restart` for every game. **Who may do what is the Discord bot's job** (trusted roles), not this API's. Server page gets a Console section (Minecraft with RCON). Every command is logged | ✅ | 2026-10-09. Xander: LAN is trusted; the bot (later its own home-tool) connects to these routes. Valheim: restart only. |
| 42 | Discord tool (working name "Discord", renamed later; replaces Starport-Assistant): `tools/discord` + `web/apps/discord` at `discord.<domain>`, in the same binary; the bot dials **out** to Discord's gateway with **`discordgo`** (approved dependency; guilds intent only, no privileged intents) and reaches games through the **games HTTP API**, not an import (ADR 0012). Token = `DISCORD_TOKEN` env only. Only `/sens` carries over (17-game table); news + lobby dropped. **Statuses:** channel per server set in the UI only; one message per board, edited. **Restart + whitelist:** verified users only (Discord user IDs in the config). Valheim whitelist = SteamID64 on `permittedlist.txt` (games tool, `permitted_list` path), "added after the next server restart". Games refuses a second action on a busy server (409). **Persona:** daily name + one of the 4 profile colors as a **per-server nickname** + per-server avatar (Modify Current Member), avatar = the household blob for that name as a looping GIF (rest → blink ×2 → look left → right → back), still PNG / nickname-only fallbacks | ✅ | 2026-10-09. Xander chose UI-only statuses, nicknames, verified-only whitelist, `discordgo`, HTTP to games. Animated per-server avatars unconfirmed until the first deploy (fallbacks logged). |
| 43 | Discord details (agent's call, review): unverified attempts become **access requests** (People page: Verify / Dismiss; newest 20 kept) so nobody looks up user IDs; `/restart` has a **2-minute cooldown** per server on top of the 409; config saves carry a **`revision`** (409 if someone saved in between); names = a shuffled pass through the list (each name once before repeats; across passes a name waits at least a third of the list, 2026-10-11 fix after Ted → Pam → Ted), colors rotate daily; the blob's seed is the day's name (Jim always looks like Jim); GIF edge is hard (GIF has on/off transparency), eyes anti-aliased; `/whitelist add/remove` replies publicly, `list` privately; status embeds show uptime as a Discord relative timestamp (no edits needed to keep it current) | 🟡 | 2026-10-09. Xander delegated ("whatever is best"); review. |
| 44 | Discord **features with on/off switches**: `features` in `config.json`, a typed struct (each feature has its own settings), new features start off. Off = its commands are removed from Discord (re-registered on save, only when the set changed) and its jobs stop; no restart. Features page in the UI. **Poll:** a native Discord poll every 1–7 days (default **every 2**, so friends don't get annoyed) at a set local time in one channel, votes open 6 h–3 days; questions written together for the group, edited in the UI, shuffled so none repeat until all were asked; schedule is a pure function of the date (`last_poll` in `state.json` prevents double posts); "Post one now" takes the next slot. **`/blob name color [animated]`:** anyone; the 4 profile colors; a 512 px transparent PNG with margin (works as a profile picture), or the blinking 256 px GIF; the page has a maker with preview + download (`GET /api/blob`) | ✅ | 2026-10-09. Xander chose: poll + blob only (no join announcements, game night, birthdays…), palette colors, PNG with optional GIF, every other day. "No engagement features" (§1) is about the tools; an opt-in bot for friends is fine. |
| 45 | Discord **status** feature (third switch): custom status text only, a new phrase every hour on the local hour, shuffled (no repeats before all were shown); 30 starter "blob" phrases (blob as noun/verb/adjective, e.g. "I'm blobbing it"), editable, `{name}` = the day's name. **Live games** (on by default): an hour when someone's on a server may show "Watching Steve play Minecraft" / "Watching 3 blobs play Valheim" instead, never two hours running | ✅ | 2026-10-09. Xander: hourly, custom text, blob-themed phrases, game status only once in a while. |
| 46 | **Tools home page** at `tools.<domain>`: one page linking to every tool (one bookmark). No profile picker, no API, no Go package (`web/apps/tools` + a mount in `main.go`). The tool list is **one TS registry** `TOOLS` in `@home-tools/ui/tools` (id = subdomain, name, description, blob seed, color); the favicon script draws icons from the same list, so page and icons never drift. Links swap the first label of the current host (`tools.x` → `fitness.x`), so the domain stays out of git. Page accent purple, blob seed `tools`; tool blobs animated like avatars (still with reduced motion). Every app's profile menu has an "All tools" link back to it (shared `ProfileMenu`, 2026-10-11); 2026-10-14 (#57): glyph tiles replace the tool blobs, and "All tools" lives in the header's tool switcher | ✅ | 2026-10-11. Xander chose the TS list (rebuild to change) over a JSON file + editor, host swapping over a configured domain, purple, animated blobs. |
| 47 | **Poll packs**: questions live in named packs (`features.poll.packs`: `{name, enabled, questions}`), each with its own switch, in `config.json`, edited in the UI; the **Overwatch** pack (21 questions, written by Xander) is a default a fresh install starts with (`pollpacks.go`). A poll = a random question from the packs that are on that wasn't asked this round; when all were, a new round (never the same twice in a row). The bot records what was asked in `state.json` (`asked_polls` key → date, `last_question`); the UI shows "asked Oct 9" and a per-pack "Start over". A question is identified by its text + answers (the same question with other answers is fine; the same poll twice isn't). Old single lists become a "My questions" pack. Replaces the stateless rotation of #44 for polls | ✅ | 2026-10-11. Xander chose editable packs in config over built-in read-only ones, one shuffled pool over taking turns between packs, and new rounds over stopping. |
| 48 | **Security pass** (from the "perfection checklist" review): (1) **cross-site writes refused** for every request (`http.CrossOriginProtection` in `httpx.Secure`): a text/plain POST from any website needed no preflight, and the console runs any Minecraft command; (2) **`DOMAIN` env** (= Caddy's): only `<tool>.<DOMAIN>` and `<tool>.internal` (the bot's own calls) are routed, against DNS rebinding; unset = any domain + a warning; (3) **headers**: CSP (`'self'` only; inline styles allowed for Svelte), nosniff, `Referrer-Policy: same-origin`, `frame-ancestors 'none'`; (4) CI runs **govulncheck** (Go → 1.27.2 for 10 stdlib fixes; 2026-11-26: Go → 1.27.4 and gorilla/websocket → the untagged fix commit `d67f418`, GO-2026-6278, as there is no release with it yet); (5) the image stamps its **commit** (`/healthz` → `ok <commit>`, startup log); (6) **fuzz tests** for the games parsers; (7) pnpm pinned by `packageManager`. Not done: staticcheck (v0.8.1 can't read Go 1.27.2 yet), non-root container (needs a `chown` on the server), Vitest, backups (open question) | 🟡 | 2026-10-11. Xander delegated ("do whatever you think is needed"); review. Skipped as not fitting: DB/migrations (#4), auth (#10), SvelteKit (#3), OpenAPI, metrics, goreleaser. |
| 49 | **Muscle recovery** (fitness phase 1 of 4: recovery → strength → what/when/why/how → polish): estimated per muscle by the server, nothing stored (`GET /api/users/{u}/recovery`, `recovery.go`). Each logged set adds fatigue = activation (primary 1, secondary 0.5) at the workout's start, halving every 24 h × a per-muscle factor (0.9 quads/calves/glutes, 1.1 hamstrings/biceps/triceps); sets of an exercise not done in the 14 days before count 1.5× (new or after a layoff); ≥ 3 = **Needs rest**, ≥ 1 = **Recovering**, else **Ready**, plus "ready Thursday", last worked, sets this week, which exercises. Stretches don't count; in-progress workouts do. Shown as 3 plain states (not percentages): Home card "Your body" (map + words) → `/body` page (map + list by state; tapping a muscle jumps to its row). Colors: the person's accent = needs rest, half of it = recovering, the plain figure = ready | ✅ | 2026-10-11. Xander chose the Home card + own page, 3 states, body-highlighter (#12). Motivation through seeing progress, no streaks or guilt (§1: no engagement features). Model constants are a first guess (48–72 h advice); tune if it feels off. 2026-10-11: refined from Xander's research notes (`docs/research/muscle-recovery.md`): per-muscle factors (Xander) + novelty 1.5× (agent, "whatever is good for beginners"; the notes' 5-day floor for a first exposure would bench every beginner for 5 days). |
| 50 | **Strength trends** (fitness phase 2): compared with yourself, never a made-up score (`GET /api/users/{u}/strength`, `strength.go`, nothing stored, finished workouts only). Weighted exercises: estimated one-rep max (Epley, sets of 1–12 reps; a single = its weight); bodyweight: most reps without added weight; cardio, stretches, timed holds: none. An exercise's change = best of the last 4 weeks vs the 4 before, else vs its first workout if ≥ a week before the latest ("since you started", so new people see progress early). A muscle's = the average over exercises with activation 1, 4-week ones preferred. Under ±2% = "holding steady". Shown on Body page rows, the Home card ("Getting stronger: …") and the exercise journey (trend line; chart and record = estimated max) | ✅ | 2026-10-11. Xander chose trend vs yourself (over a 0–100 score or body-weight levels), all three places, bodyweight by reps. The since-start fallback, 12-rep cap and ±2% band are the agent's call. |
| 51 | **What a plan / week works** (fitness phase 3, part 1): computed in the frontend from plans + catalog (`features/training`), nothing stored. Sets per muscle = suggested sets (empty = 3) × activation; cardio and stretches don't count. **Plan editor** "What this plan works", live: the muscle map shaded Light (1–2) / Solid (3–5) / A lot (6+), the same in words, and notes: 10+ sets for one muscle in one workout = warning (6–8 hard sets already take 3–4 days); an imbalanced pair (chest↔back, quads↔hamstrings, biceps↔triceps: one side ≥ 3 sets, the other < a third) = an info "pairs well with a … day" (a push day is fine on purpose). **Routine** "What your week works": weekly shades 1–4 / 5–9 / 10+, a warning for main muscles under 5 sets a week (under 2 when the goal is staying fit), an info for 5–9 ("10+ builds it faster", only when building muscle or no goal; 2026-10-11, was a flat "under 10" warning that the starter routines themselves failed), imbalanced pairs, and a muscle worked hard (3+ sets) on back-to-back days (Sun→Mon too). No score. The muscle map now takes shades 0–3 (`--color-muscle-light/medium/strong`) | ✅ | 2026-10-11. Xander chose map + 3 levels + checks (no score), plan + week first. Agent's calls: per-plan balance is info not a warning, the 10-set line, no "over 20 a week" warning (debated evidence). |
| 52 | **Today card checks recovery** (fitness phase 3, part 2): before today's plan is done, the muscles it works hard (3+ sets) are checked against #49: any that need rest → "Chest and triceps still need rest: ready Wednesday" + **"Start ‹plan› instead"** (the plan with nothing hard that needs rest and the most sets on ready muscles), or "go lighter" if none fits; only recovering → "fine to train, maybe a set less"; all ready → "Everything this plan works is ready". No routine → "Ready to train: back and core" + a suggested plan. Rest days say nothing (rest is the plan). Frontend only (`features/training`, `home/today-readiness`) | ✅ | 2026-10-11. Xander: "keep going" (agent's design within phase 3); review. |
| 53 | **Routine builder** (fitness phase 3, part 3): "Build a routine for me" on the Plans page (`/plans/build`): days a week (2 → full body A/B Mon+Thu, 3 → A/B/A Mon/Wed/Fri, 4 → upper/lower ×2 Mon/Tue/Thu/Fri), equipment (gym / dumbbells / bodyweight), goal (build muscle: 4 sets main lifts + 3 small, 90/60 s; get stronger: 4 + 3, 150/90 s; stay fit: 2, 60 s; plus rep advice). Templates = movement slots filled per equipment with free-exercise-db exercises (`features/training/routine-builder/templates.ts`). Live preview: the week, its exercises, what it works. "Use this routine" saves the plans as normal shared plans with fixed IDs (`starter-<template>-<equipment>-<goal>`, so the household shares one copy and nobody's edits are overwritten; archived ones come back) and sets the person's schedule + goal, asking before replacing a routine. `build` is a reserved plan ID | ✅ | 2026-10-11. Xander chose templates that become real plans, the Plans page (not onboarding), and days + equipment + goal (not experience). Exercise picks, splits and sets are the agent's; every combination was simulated against the catalog (bodyweight biceps stays low: the hint says so). |
| 54 | **Why/how notes** (fitness phase 3, part 4). **Workout mode**, per exercise counted in reps: "Aim for 8–12 reps · stop 1–2 short" (by the profile's goal: muscle/none 8–12; strength 4–6 on big lifts = 3+ muscles in the activation, else 8–12; stay fit 10–15 and endurance 15–20, stop 2–3 short), a tip from last time (double progression: every set at the top of the range → add a little weight; else beat last time by a rep; bodyweight → a harder version; first time → pick a weight you could do a few more times), and a "Why?" that opens in place. **Guide page** `/guide` "How training works": how hard, reps, sets, how often/rest, getting stronger, every workout (warm-up, form, rest, pain). Linked from Home (a card), the Body page (#rest), plan/week notes (#sets) and the builder (#reps). The shared router now keeps `#section` in links and leaves same-page anchors to the browser | 🟡 | 2026-10-11. Xander: "do the why/how notes" (content and placement are the agent's; review the wording). Rules in `features/training/guidance.ts`. |
| 55 | **Polish pass** (fitness phase 4), from clicking through every screen at phone size: every `.btn` shrinks slightly on press (`scale: 0.97`, all tools) and secondary/quiet/icon buttons tint; Home without a routine leads with **Build a routine for me**; on Plans the builder lives in "Your routine", which comes first on phones; the **exercise picker** shows your exercises, then the household's plans', then beginner-level first, shows the level, and search matches muscles in everyday words ("bicep", "quads", "abs", "back"); workout mode caps the photo on phones so the first set is on screen; **Finish shows a summary** (time, sets, exercises, new records vs each exercise's all-time best, the muscles it worked) with a short staggered entrance (none with reduced motion) | 🟡 | 2026-10-11. Xander: "do the polish pass" (the list and fixes are the agent's; review). |
| 56 | **Goals with rep ranges**: `Goal` = muscle (build muscle), strength, strength_size (strength + size), fat_loss (lose fat, keep muscle), bone (bone health / healthy aging), general (stay fit), endurance; each has a rep range for big lifts (3+ muscles) and small ones, an effort ("stop 1–2 short" / "2–3"), and a note (`features/training/guidance.ts` `GOALS`; the guide's table reads it). A person picks theirs under Plans → Your routine; a **plan may have its own `goal`** (optional, `omitempty`), which wins in workout mode for whoever does it; the plan editor shows each exercise's range. Bone health and staying fit get the gentler weekly check | ✅ | 2026-10-11. Xander chose the goals (hypertrophy and "large muscles" = one) and person goal + optional plan goal. Ranges are the agent's from common guidance (bone: start 8–12/10–15, heavier once form is solid). |
| 57 | **One product, not four apps** (design-system pass). **Look:** Inter (variable, bundled) replaces Figtree; cooler neutrals (zinc); titles bold not extrabold, one heading scale set in `app.css`; 8px corners for buttons/inputs, 12px for cards/dialogs/menus, pills only for tags/toggles/avatars; flat cards, shadows only on floating things; no tinted hero cards, no greeting headline ("Summary" + the date); blobs only as avatars (tools get glyph icons on colored tiles, `ToolIcon`; This week uses circles). **Shell:** a **tool switcher** top left in every app (icon + name → every tool + All tools; the profile menu's "All tools" moved there); header links are underlined tabs. **Shared pieces** in `@home-tools/ui`: `PageHeader`, `Section`, `Card`, `Field`, `EmptyState`, `Skeleton`/`SkeletonGroup`/`PageSkeleton`, `Toast` (`toast()`, shown by AppShell), `Badge`, `ConfirmDialog`, `ToggleSwitch` (moved from discord), shared `.menu` + `placeUnder`; inputs/selects styled once in `app.css`; content width tokens. **Behavior:** skeletons instead of blank pages; saves confirmed by toasts (Discord settings, plans, routine, weight; archiving a plan offers Undo); server actions confirm with `ConfirmDialog` and report by toast; server status as badges; games server page is a two-column dashboard with the log + console as one panel (warnings/errors colored). Favicons and iPhone icons redrawn from the same tiles (`deploy/icons/https.png` = the Home Tools tile). Rules: `web/DESIGN.md` §7–8 | ✅ | 2026-10-14. Xander chose Inter, avatars-only blobs, rounded rects over pills, the header switcher, toasts and skeletons ("feel like an Apple / Google / Atlassian product, not vibe coded"). Specific layouts, copy trims and colors are the agent's; review. |
| 58 | **Game covers** (games home as a browse page): server cards are tall 3:4 covers (2 across on phones), state and players as dark chips over the art, name + one line under it; stopped servers fade to gray; hover lifts the cover off an accent block. **Art is dropped in, not configured or bundled:** `data/games/art/<server id or game>[-icon].{webp,jpg,jpeg,png}` (a server's own file beats its game's), served at `GET /api/servers/{id}/art/{cover\|icon}`; `serverView.art` lists which exist. Official game art is the owner's to add on his server; the repo ships only original drawn scenes (`game-cover`) as the fallback | ✅ | 2026-10-14. Xander chose tall, Twitch-like cards with official game art; the agent can't bundle or redraw the games' art, so it's a drop-in folder with original fallbacks. File naming and the route are the agent's; review. |
| 59 | **Send from the dashboard**: a Send page in the Discord app (`/send`) posts a message, a poll, or both as the bot, in any channel it may post in: channel, Message/Poll switch, question + 2–10 answers (Enter adds the next), one or more answers, open 1 h–1 week, optional text above the poll, "Ping @everyone"; a live Discord-style preview beside it; a toast with "Open" links to the posted message. `POST /api/send` (`announce.go`: `Post`, `Validate` against Discord's limits, `Bot.Send`); nothing stored, separate from the scheduled poll (#44), which can stay off. Mentions are off except @everyone when ticked. **No slash command:** only the dashboard (LAN, #10) can make the bot speak | 🟡 | 2026-10-15. Xander: friends don't like the scheduled polls; wants to post game night polls and messages himself, dashboard or command ("your choice"). Agent chose the dashboard (a real composer + preview, and nobody in Discord can trigger it, so no "only me" check needed); review. |
| 60 | **Discord app reorganized**: **Bot** (`/`) is an overview: today's persona, online/offline, servers it's in, its status line, invite; a callout when someone asks for access; a card per feature with what it's doing and On/Off (each opens its settings); the slash commands with who may use them and which are off. **Features** (`/features/<id>`) holds every setting, one feature at a time: Game statuses, Daily name, Scheduled polls, Bot status, Blob maker (a list on the left, sideways tabs on phones). One registry (`features/bot/feature-list`) drives both. Send and People unchanged | 🟡 | 2026-10-15. Xander: the bot page was "kinda crazy"; move names, game statuses, polls, blob etc. into sub-tabs under Features, home shows status, servers, and what's enabled. Layout and naming are the agent's; review. |
| 61 | **Find people instead of typing IDs**: the People page searches the bot's servers by name (`GET /api/members?q=`, Discord's Search Guild Members, which needs **no privileged intent**, so #42's guilds-only stays) and verifies with one tap; results show display name (server nickname > display name > username), @username and their Discord picture. Pictures for every person on the page (requests, results, verified) come through `GET /api/members/{id}/avatar` (Get User → 64 px avatar from `cdn.discordapp.com` only, cached a day / failures an hour, ≤ 500), so the browser never calls Discord and the CSP stays `'self'` (like #40's heads). Typing an ID stays as a fallback. Nothing new stored: verified people stay `{user_id, name}` | 🟡 | 2026-10-15. Xander: add people in the server by display name and picture so IDs aren't typed by hand. Search over a full member list (which needs the Server Members intent) is the agent's call; review. |
| 62 | **Desktop layouts filled** (wide screens only; phones keep one column): **Fitness Home** = Today, the weekly weight check-in (moved under Today), **Recent workouts** (last 3 finished; "All" → Progress) and the guide on the left, This week + Your body on the right; phones read Today → check-in → week → body → recent → guide. **Discord Bot** uses the full page width: the bot across the top, Features (2 across) and Commands side by side (commands stack by their own width, a container query). **Games** servers: covers on the left, **Playing now** (everyone online, with their server) and **Recent activity** (latest 6 joins/leaves across servers, from #40's data) beside them; below on phones | 🟡 | 2026-11-26. From the UI review (empty left column on Home, blank right third on Bot, covers in a corner on Games). Contents of the new side panels are the agent's; review. |
| 63 | **Tool mascots + branded home page** (Xander's Home Tools cover: graph-paper grid, heavy uppercase wordmark, colored blobs with eyes). Each tool gets a **mascot**: a blob in its color seeded from its name (same blob code as avatars, so it blinks and glances) holding one prop in place of an icon (Fitness a dumbbell, Games a controller, Discord a typing speech bubble, Home Tools a roof); `ToolMascot` in `@home-tools/ui`. The tools home page = a hero (grid fading out, `HOME TOOLS` wordmark at weight 900, one line, the four mascots floating in the corners with a slow bob) + one big card per tool (its mascot on a grid stage in its color, name, line, "Open"; chunky bottom edge, presses down; the mascot hops on hover/tap/focus). No motion with reduced motion. Props are dark on light, light on dark (`--color-mascot-prop`). Amends #57's "blobs only as avatars" for this page; icon tiles stay in the switcher and favicons until decided | 🟡 | 2026-11-26. Xander: the icon tiles feel AI-made; wants a Duolingo-like vibe at Netflix/Duolingo quality, a hero, a larger scroll, branding like his cover. Props, layout, motion and copy are the agent's; review. |
| 64 | **The mascot look across every app** (follows #63). **Mascots replace icon tiles everywhere**: the header's tool switcher, each app's favicon (the mascot alone; its prop dark or light with the browser theme) and home-screen icon (the mascot on its tinted grid), the profile picker (mascot over the tool's name in heavy capitals), empty states, page skeletons (bobbing above the shapes) and failed loads (tipped over). `ToolIcon` is gone; the props are data (`tool-mascot/props.ts`) shared by `ToolMascot` and the favicon script (`tool-mascot/static.ts`). Each app calls `setAppTool('<id>')` in `main.ts` so shared pieces know their mascot. **Depth**: a solid edge, no blur, like the Home Tools cards: filled and secondary buttons stand on a 3 px edge (`--color-accent-edge`, `--color-danger-edge`) and sink into it when pressed; cards get a 2 px edge (`--edge-card`); link cards a 4 px one that presses down (`.pressable`). **Grid**: the cover's graph paper, faint, behind the top of every page (`.page-grid`), fading out by ~22 rem. Amends #55's press shrink (quiet/icon buttons keep it) and #57's flat cards | 🟡 | 2026-11-26. Xander: carry the mascots into the other apps; cards and buttons should have the hero's depth. Edge sizes, which cards get edges, the picker wordmark and the tipped-over error mascot are the agent's; review. |
| 65 | **Workout mode, one set in focus** (streamlined, less at once): the set you're on is one big card (reps and weight as − / + steppers that still take typing, weight in 5 lb / 2.5 kg steps snapped to the step; min + sec and distance as big boxes), "Last time" beside it, the rep target under it, one **Log set** button; logged sets fold into short rows above (tap = correct it: Save changes / Not done yet / Remove; unsaved edits are put back on leaving), sets to do into rows below (tap to bring forward). Rest is a slim bar at the bottom (time, "Next: set 3 · 8 × 135 lb", −15 / +15 / Skip, an emptying accent line) instead of the big ring, so the next set stays on screen. All sets of an exercise logged → the mascot with "All 3 sets done · Up next: …" and **Next** turns primary. **Phones:** photos, how-to and the target's "Why?" move into a bottom sheet behind the exercise's thumbnail; "Exercise 2 of 5" opens a sheet of every exercise (jump to one, "+ Add exercise"). **Wide screens:** the guide sits beside the sets. Components: `components/stepper`, `components/sheet` (fitness). Amends #35 (rest timer look), #54 (where the notes sit), #55 (no photo cap needed) | 🟡 | 2026-11-29. Xander: make workout mode easier and more streamlined, less information at once, same design. Layout, steppers and what moves into sheets are the agent's; review. |
| 66 | **Game servers are created as ZimaOS apps** (game server management, phase 1): "New server" in the games tool installs the server through ZimaOS's **app management API** (`/v2/app_management/compose`, the one the ZimaOS dashboard uses; signs in with a ZimaOS account from `ZIMAOS_USERNAME`/`ZIMAOS_PASSWORD`), so servers show up and stay manageable in ZimaOS; Docker through the socket proxy still watches, starts and stops them. Game-specific parts live in **adapters** (`tools/games/adapter*.go`: catalog entry, settings schema, container, readiness line); a new game = a new adapter. Three-step wizard (Game → Settings → Review, ZimaOS dry run before Create) + live progress; servers Home Tools made can be removed (exact name typed; files kept unless ticked). Existing hand-configured servers work as before | ✅ | 2026-11-29. Xander chose ZimaOS's app API over creating containers directly through Docker. ADR 0013. |
| 67 | Phase 1 details (agent's calls, review): images **`itzg/minecraft-server`** (one setting switches Vanilla/Paper/Purpur/Fabric/Forge/NeoForge) and **`lloesche/valheim-server`**; files in **`/DATA/AppData/<server>`** (`GAMES_STORAGE`); **no login** still (#10): browsers send only a game + settings (never a compose file or a path), the compose file is built server-side, and every create/remove/start/stop/restart/command goes to **`games/audit.jsonl`**; random RCON password per new Minecraft server, reached at `host.docker.internal`; **discovery** lists unmanaged ZimaOS game apps read-only (adoption is phase 2); `GAMES_ADDRESS` shown as "Join at" | 🟡 | 2026-11-29. Proposed in the thread; Xander hasn't objected yet. Spec §10 asks for authenticated management and separate admin permissions: open question for phase 2. |

Every decision goes in this table. Decisions that shape the architecture
also get an ADR in `docs/decisions/` (index and template in its README;
ADRs exist for #3–#6, #8–#10, #24, #31–#33, #37, #41–#42, #66).

## 5. Tool briefs (scope, not specs)
### Fitness (`fitness.<domain>`): mostly CRUD
- **Profile:** shared name, color, units, birthday (#24); fitness adds
  height, a routine and a weight log (#26, #28).
- **Exercise:** name, primary/secondary muscles, instructions, media.
  Later: guidance per goal (strength: low reps/high weight vs endurance/hypertrophy).
- **Session (workout):** user, start/end, entries `[{exercise, sets}]`;
  a set holds whichever metrics the exercise tracks.
- **Plan:** a template listing exercises (+ suggested sets); does *not*
  enforce sets/reps/weight. Starting a session from a plan pre-fills it.
- **Routine:** per person, which plan on which weekday (#33).
- **Progress:** derived from sessions (and snapshots) for charts per exercise/user.

### Game Server Manager (`games.<domain>`): v1 built (#37), see `tools/games/AGENTS.md`
- Creating servers as ZimaOS apps (#66, phase 1 of Xander's game server
  management spec): adapters, New Server wizard, discovery, removing.
  Next phases: console/files/config editors + adopting existing servers,
  then plugins/mods/worlds, then schedules/backups/updates.
- Servers: Valheim + Minecraft as Docker containers on ZimaOS.
- Start / stop / restart via the Docker Engine API (unix socket).
- Live logs (stream to browser; SSE or WebSocket, decide later).
- Players: Minecraft via RCON (`list`); Valheim via Steam A2S query or log parsing.
- Console commands: Minecraft RCON; Valheim TBD.
- HTTP API for the Discord bot (#41): whitelist + restart routes;
  the bot decides which Discord users may use them.

### Discord (`discord.<domain>`): built (#42), see `tools/discord/AGENTS.md`
- Bot: `/sens`, `/restart` + `/whitelist` for verified people, live
  server status messages, a daily blob persona (name + color).
- Features with on/off switches (#44, #45): a poll every few days (questions in packs, #47), `/blob`, an hourly blob status.
- Settings page: today's persona and connection, status channels,
  names, verified people and access requests.

### Tools home page (`tools.<domain>`): built (#46)
- One bookmark: a shortcut per tool (its blob, name, one line).
- New tool = one entry in `TOOLS` (`@home-tools/ui/tools`).

### Later ideas (do not build yet)
Recipes, Projects (Jira-like), …: each = one `tools/<name>` + one web app.

## 6. Working conventions
- Go: `gofmt`, `go vet`; errors wrapped with context (`fmt.Errorf("...: %w", err)`);
  table-driven tests; no globals for state; pass dependencies explicitly.
- JSON: snake_case keys; units in the key name (`_kg`, `_sec`, `_m`).
- Web: TypeScript strict; components small; no state library until needed.
- Web layout: one folder per component or module, never a loose file.
  Folders are kebab-case; Svelte files are PascalCase (Svelte components
  must be capitalized when used: `<ProfilePicker />`).
  Generic UI (knows no domain) and anything two apps share lives in
  `@home-tools/ui` (`web/packages/ui/src/<module>/`); an app's own
  generic pieces go in its `src/components/<name>/`.
  `src/features/<feature>/` = everything for one feature (its components,
  api, types, helpers), e.g. `features/profiles/profile-picker/`:
  `ProfilePicker.svelte` + `index.ts` (re-export; Vite can't resolve an
  `index.svelte`) + `types.ts`/`utils.ts` only when needed. Import the
  folder via `@/...` (= `src/`; alias in vite.config + tsconfig).
- Commits: small, imperative mood; one concern per commit.
- Branches: `main` always works (deployable at any moment). Work happens on
  short-lived branches named `feature/<thing>`, `fix/<thing>` or
  `experiment/<thing>`; merge to `main` when `make check` and
  `pnpm --dir web check` pass, then delete the branch. Days, not weeks.
- Before writing code, read the nearest README/AGENTS.md in that directory.
  Each tool has its own `tools/<name>/AGENTS.md` (fitness: data layout,
  rules, API, how to add a feature). New tool: `docs/adding-a-tool.md`.

## 7. Status (2026-10-08)
Live at `https://fitness.<domain>` on ZimaOS (#31, #32). History of how it
got here: `git log`.
- **Done:** host routing (`-tool` for dev); `@home-tools/ui`; shared profiles (picker, manage mode, blob avatars, accent
  colors); fitness onboarding (height, weight); home (Today card, this
  week, weekly weight check-in); plans + routine planner; workout mode
  (pre-filled sets, rest timer + chime, photo demo + how-to, cardio with
  optional distance, add exercises, empty workouts, discard); HTTPS (Caddy, DNS-01); CI images on GHCR; docs (ADRs, tool guide,
  adding-a-tool).
- **Games (#37, #38, ADR 0011):** server cards with status and players,
  ⋯ menu for start/stop/restart, server page with players and live log;
  runs on the real server via the socket proxy. Minecraft players via
  RCON with heads; Valheim players and both games' joins/leaves from the
  log (#40); Minecraft console + whitelist/restart API for the bot (#41).
- **Progress (#39):** summary, weight chart, per-exercise journeys
  (chart, records, every workout's sets), recent workouts. Replaces History.
- **Discord (#42, ADR 0012):** bot with `/sens`, `/restart`,
  `/whitelist` (Minecraft + Valheim's permitted list), status boards,
  daily blob persona; settings page (Bot, Features, People). Features
  (#44, #45): poll every few days, `/blob` maker, hourly status. Not yet run against real
  Discord.
- **Tools home page (#46):** `tools.<domain>` links to every tool.
- **Fitness phases 1–2 (#49, #50):** muscle map + recovery on Home ("Your
  body") and its own page (`/body`); strength trends per muscle and
  exercise. Phase 3 (#51, #52): plan editor and routine show what they
  work, with notes; the Today card checks recovery and offers a swap;
  "Build a routine for me" (#53); why/how notes in workout mode and a
  guide page (#54). Phase 4 polish (#55): button feedback, beginner
  entry points, a smarter exercise picker, phone layout in workout mode,
  a workout summary with records. Goals with rep ranges, per person and
  per plan (#56). Then
  phase 4, polish.
- **Not built yet:** games server config editor.
- **Open decisions:** #67 (review the game server defaults), #65 (review the streamlined workout mode), #54 (review the guide's wording), #55 (review the polish pass), #29 (review the
  profile management flow), #43 (review the Discord details), #48
  (review the security pass; set `DOMAIN` on the server).
- **Next:** deploy
  the bot (deploy/README.md → Discord bot), confirm per-server animated
  avatars, pick the bot's real name.

## 8. Improvements (later, not urgent)
- **Backups (not set up, 2026-10-11):** the data folder
  (`Vault/Apps/HomeTools`) has no copy anywhere. Proposed: daily in-app
  `.tar.gz` snapshots (without the re-downloadable exercise photos, keep
  14) + a copy off the server (destination undecided) + a restore runbook.
- Recovery from the research notes (`docs/research/muscle-recovery.md`)
  that need data we don't log yet: effort per set (reps in reserve or
  "to failure", the biggest factor), compound / eccentric flags
  (free-exercise-db has `mechanic`; not imported), and a readiness check
  from performance (fewer reps than last time = not recovered).
- Avatar maker (#22): flat 2D avatars from SVG parts on the profile color.
- Workout mode: a mute toggle for the rest chime, if it turns out to be
  annoying in a shared gym.
- Profile picker → app: a smooth wipe transition in the chosen person's
  accent color when a profile is tapped (respect reduced motion: fade or
  instant). Likely the View Transitions API or a full-screen accent
  overlay that sweeps across, then reveals home.
