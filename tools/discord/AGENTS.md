# Discord tool: agent guide

The household's Discord bot and its settings page at `discord.<domain>`
(decision #42, ADR 0012). "Discord" is a working name; the tool will be
renamed. Read the root `AGENTS.md` first; this file is what's specific
to the bot.

## What it does
- `/status`, `/avatar`, `/teams` and the Quote message action use Discord interaction
  data and, for /status, fixed public feeds. No household usage entries for these actions. Keep autocomplete
  verified-only and live game presence opt-in for new configurations.
- `/sens`: mouse sensitivity between 17 games (+ DPI, cm/360°). Anyone.
- `/start`, `/stop`, `/restart <server>`: verified people only; one at a time per server
  (games answers 409), and not again within 2 minutes (`restartCooldown`).
- `/whitelist add|remove|list <server> [player]`: verified people only.
- Household commands, /sens and /blob are recorded (`usage` in `state.json`: who, when, command + server/player; newest 50), for the chat's "who used the bot".
  Minecraft names over RCON; Valheim SteamID64s (or a
  `steamcommunity.com/profiles/…` link) on its permitted list, applied at
  the next restart (the reply says so).
- **Status boards:** per (server, channel) one message the bot keeps
  editing. Set on the settings page only.
- **Persona:** a new name (from the config's list) and color (the 4
  profile colors) every local midnight, as a per-server nickname + avatar.
  The avatar is the household blob (decision #22) for that name, animated.
- Unverified people who try a verified-only command become **access
  requests** on the People page (Verify / Dismiss). Or search the bot's
  servers by name there and verify with one tap (#61); typing a user ID
  is the fallback.
- **Send (#59):** the Send page posts a message and/or a poll as the bot
  in a channel picked there (game night votes, announcements). Nothing
  stored; no slash command, so only the dashboard can make the bot speak.
  Pings nobody unless "Ping @everyone" is ticked.

### Features (#44): each with an on/off switch
- **Poll:** a native Discord poll every `every_days` (1–7, default 2) at
  `post_at` (local time) in one channel, open `duration_hours`.
  Questions come in **packs** (#47): `{name, enabled, questions}` in
  `features.poll.packs`, edited on the Features page; defaults in
  `pollpacks.go` (Overwatch). Each poll is a random question from the
  packs that are on, not yet asked this round (`nextQuestion`); when all
  were, a new round starts (never the same one twice in a row). The
  record is `asked_polls` (key → date) + `last_question` in `state.json`;
  key = question + answers joined by `\x1f` (same question with other
  answers = another poll; editing one makes it new). A config from
  before packs gets the defaults plus its old list as "My questions".
- **`/blob [name] [color] [animated]`** opens a private editor for anyone. Share posts the PNG 512 px (transparent,
  with margin) or the blinking GIF 256 px. The page has a maker with the same RGB rendering.
- **Status:** the bot's custom status, a new phrase every local hour
  (`rotate` keyed by the hour), `{name}` = the day's name. With
  `live_games`, an hour when someone's playing may say "Watching Steve
  play Minecraft" instead, never two hours running. Resent on reconnect
  (Discord forgets it).
- **Adding a feature:** a struct in `Features` (`model.go`, zero value =
  off, defaults in `fillDefaults`, rules in `Validate`); its commands in
  `commands(f)` behind its switch (and a check in `handle`, since Discord
  may lag a moment); its job as a loop in `Run` that re-reads the config
  and wakes on `Changed`; its settings component (with a `ToggleSwitch`)
  as an entry in `feature-list` + a branch in `features-page`.

Both /sens and /blob accept optional prefills. Drafts expire after 15 minutes
or on restart. See [message design](COMPONENTS.md) for the modal adapter,
ownership checks, and live tests.

## Where things are
| File | What |
|---|---|
| `model.go` | `Config` (`revision`, `status_boards`, `verified`, `names`), limits, `Validate`. |
| `store.go` | `config.json` (people edit) + `state.json` (bot writes: board message IDs, access requests ≤ 20). Verified IDs in a set (O(1) per command). |
| `bot.go` | Gateway connection (guilds intent only), command registration, persona loop, caches (games list, avatars), cooldowns, `View` for the page. |
| `commands.go` | Slash command definitions; handlers on plain values (`invocation` → `responder`), so they're tested without Discord; autocomplete. |
| `boards.go` | Status board sync: one games request per tick, edit only when a card's hash changed. |
| `cards.go`, `editor.go`, `editor_api.go`, `select.go` | [V2 cards, disclosure, private comparisons and live checks](COMPONENTS.md). |
| `games.go` | Client for the games HTTP API (`Games` interface; fakes in tests). |
| `sens.go` | The conversion table (from Starport-Assistant) and math. |
| `persona.go` | `PersonaFor(date, names)` and `rotate` (shuffled turns; across passes an item waits ≥ n/3 + 1 turns), both pure. Shares the blob's seeded generator. |
| `poll.go` | Poll schedule (`nextPollSlot`, pure), question pick (`nextQuestion`, pure), the posting loop, "post now". |
| `pollpacks.go` | Default poll packs (a fresh install starts with them). |
| `service_*.go` | Public /status command, [coverage and live tests](COMPONENTS.md#public-service-status). No household game lookups. |
| `status.go` | Hourly status: `pickStatus` + `gameStatus` (pure), the loop. |
| `blob.go` | Go port of the frontend blob (shape + face); tested against the TypeScript's numbers. |
| `raster.go` | Scanline polygon fill with anti-aliasing (edge table + active list). |
| `avatar.go` | The animation script (rest → blink ×2 → look left → right → back) → GIF, plus a still PNG. |
| `announce.go` | Posts from the Send page (#59): `Post` + `Validate` (Discord's limits), the message it becomes (`message`, mentions off except @everyone), `Bot.Send` → link to the message. |
| `members.go` | People search (#61): `SearchMembers` (Search Guild Members per server, no privileged intent; bots left out; `mergeMembers` is pure) and `faces`, the avatar cache (Discord's CDN only, a day / an hour on failure, ≤ 500). |
| `handlers.go` | Settings API. |

UI: `web/apps/discord` (Svelte, shared `AppShell`), pages (#60):
- **Bot** `/` (`overview-page`): `today-card` (persona, online, servers,
  status line, invite), an access-request callout, a card per feature
  (summary + On/Off, links to its settings), `commands-help`.
- **Send** `/send` (`send-page` + `send-preview`, #59).
- **Features** `/features/<id>` (`features-page`): one feature at a time
  from `feature-list` (the registry: id, label, icon, on/off, one-line
  summary): `game-statuses` → `status-boards`, `names` → `name-list`,
  `polls` → `poll-settings` (→ `poll-packs` → `poll-questions`), `status`
  → `status-settings`, `blob` → `blob-maker`. A new feature = an entry in
  `feature-list` + a branch in `features-page`.
- **People** `/people` (`people-page`): requests, search to add (#61),
  the verified list; `member-avatar` draws anyone's picture (initial
  until it loads).
`settings` is the shared state (polls the bot every 15 s while visible;
saves with the revision, reloads on 409).

## Configuration
- **Token:** `DISCORD_TOKEN` env var only (never in files, flags or the
  UI). Without it the bot stays offline; the page says so.
- `data/discord/config.json`: hand-editable, loaded strictly; the bot
  reads the store on every use, so saves apply at once.
- **Time zone:** `TZ` env (e.g. `America/New_York`); "midnight" (persona)
  and poll times are local to it. Unset = UTC. The zone data is built
  into the binary (`time/tzdata` in `main.go`): the image has none.
- `-games-url`: where the games API is. Default: this same server
  (`http://127.0.0.1:<port>`, `Host: games.internal`; host routing only
  looks at the first label).
- Discord developer portal: a bot with **no privileged intents**.
  Invite with the link on the page (view channels, send messages, embed
  links, attach files, read history, change nickname, send polls; no
  admin).

## API
| Method + path | Does |
|---|---|
| `GET /api/config` | The config. |
| `PUT /api/config` | Replace it. Body's `revision` must be current: 409 otherwise (someone else saved). 400 = a rule broke. Answers with the new revision. |
| `GET /api/bot` | Connection (`connected`, `error`, `user`, `invite_url`), `guilds` with postable text channels, today's `persona`, `requests`, `poll_asked` (question key → date, this round), games `servers` (+ `servers_error`). |
| `DELETE /api/requests/{user}` | Dismiss an access request. |
| `POST /api/poll` | Post the next poll now (takes the next slot). 409 = off, no questions, offline, or Discord refused. |
| `POST /api/poll/reset` | `{"pack": "Overwatch"}`: forget which of its questions were asked this round ("Start over"). 404 = no such pack. |
| `POST /api/send` | `{channel_id, message?, everyone?, poll?: {question, answers, multi?, duration_hours}}`: post it now (#59). 201 `{url}` (the message in Discord); 400 = a rule broke; 409 = offline, unknown channel, or Discord refused. |
| `GET /api/members?q=jo` | People in the bot's servers whose username or nickname starts with `q` (1–32 chars): `[{user_id, name, username}]`, ≤ 10, no bots (#61). 409 = offline or Discord refused. |
| `GET /api/members/{user}/avatar` | Their Discord picture (64 px), fetched and cached here. 404 = none to be had (the page shows their initial). |
| `GET /api/blob?name=&color=[&animated=1]` | The blob `/blob` would send (immutable cache). |
| `GET /api/persona.gif` / `.png` | Today's avatar, animated / still (ETag per persona). |

## Gotchas
- **Discord answers within 3 s or the command fails.** Slow work
  (restart, whitelist) replies first, then edits that reply (valid 15 min).
- **Commands are registered globally on every connect** (bulk overwrite:
  idempotent; removed commands disappear). New options can take a moment
  to show in Discord's client.
- **Autocomplete isn't enforced by Discord:** people can type any server;
  `pickServer` checks it.
- **Per-server avatars:** Modify Current Member with `avatar`. If an
  animated one is refused, the still PNG is tried, then nickname only.
  Unverified at the time of writing (2026-10-09): check the bot log on
  first deploy.
- **Status boards survive restarts** through `state.json`; a message
  deleted in Discord is posted again; a board removed in the UI has its
  message deleted.
- **Local dev:** `make run TOOL=discord` serves only Discord, so its games
  calls 404. Run games separately (`go run ./cmd/home-tools -tool games
  -addr :8081`) and start Discord with `-games-url http://127.0.0.1:8081`.
  A test bot (own token, own test server) avoids touching the real one.
