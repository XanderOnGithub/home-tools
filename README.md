<p align="center">
  <img src="banner.jpg" alt="home-tools" width="100%">
</p>

<h1 align="center">Home Tools</h1>

<p align="center">
  Small self-hosted tools for one household. Tools, not a product.
</p>

<p align="center">
  <img src="https://img.shields.io/badge/Go-1.27+-00ADD8?style=flat-square&logo=go&logoColor=white" alt="Go 1.27+">
  <img src="https://img.shields.io/badge/Svelte-5-FF3E00?style=flat-square&logo=svelte&logoColor=white" alt="Svelte 5">
  <img src="https://img.shields.io/badge/TypeScript-3178C6?style=flat-square&logo=typescript&logoColor=white" alt="TypeScript">
  <img src="https://img.shields.io/badge/Vite-646CFF?style=flat-square&logo=vite&logoColor=white" alt="Vite">
  <img src="https://img.shields.io/badge/Node-24+-5FA04E?style=flat-square&logo=nodedotjs&logoColor=white" alt="Node 24+">
  <img src="https://img.shields.io/badge/pnpm-10-F69220?style=flat-square&logo=pnpm&logoColor=white" alt="pnpm 10">
  <br>
  <img src="https://img.shields.io/badge/Docker-2496ED?style=flat-square&logo=docker&logoColor=white" alt="Docker">
  <img src="https://img.shields.io/badge/Caddy-1F88C0?style=flat-square&logo=caddy&logoColor=white" alt="Caddy">
  <img src="https://img.shields.io/badge/GHCR-181717?style=flat-square&logo=github&logoColor=white" alt="GHCR">
  <img src="https://img.shields.io/badge/storage-plain%20JSON-555?style=flat-square" alt="Plain JSON storage">
  <img src="https://img.shields.io/badge/accounts-none-555?style=flat-square" alt="No accounts">
</p>

---

Running on a home server, reachable only on the home network. **No accounts,
no tracking, no lock-in.** All data is plain JSON files you can read, edit
and back up by copying a folder.

Everyone picks their profile Netflix-style; there are no passwords (it's a
trusted home network).

## Tools

| Tool | Address | What it does |
| --- | --- | --- |
| **Home Tools** | `tools.<domain>` | One page with a shortcut to every tool, so there's one thing to bookmark. |
| **Fitness** | `fitness.<domain>` | Plans, a weekly routine per person, workout logging built for a phone at the gym, muscle recovery, strength trends and progress charts. |
| **Game servers** | `games.<domain>` | Create and run Minecraft, Valheim, Terraria, Project Zomboid, 7 Days to Die and Enshrouded servers as ZimaOS apps: players, whitelists, mods, settings, live logs and a console. |
| **Discord** | `discord.<domain>` | The household's Discord bot: `/start`, `/stop`, `/restart` and `/whitelist` for game servers, live status boards, polls, a daily blob persona. |
| **Chat** (optional) | `chat.<domain>` | Ask about the other tools in plain words, answered by a small model on your own GPU (Ollama). Anything that changes something waits for your Confirm. |

<p align="center">
  <img src="docs/screenshots/tools-home.png" alt="The Home Tools page: a wordmark, the tool mascots and one card per tool" width="100%">
</p>

### Fitness

<p align="center">
  <img src="docs/screenshots/fitness-home.png" alt="Fitness home: today's plan, the weekly weight check-in, recent workouts, this week and a muscle map" width="66%">
  <img src="docs/screenshots/fitness-body-phone.png" alt="The Your body page on a phone" width="22%">
</p>

- **Plans and a routine.** Plans are a shared household list of exercises;
  each person picks which plan goes on which weekday. "Build a routine for
  me" makes one from days a week, equipment and a goal (build muscle, get
  stronger, lose fat, bone health, stay fit, endurance…).
- **Workout mode** for a phone at the gym: one set in focus with − / +
  steppers, last time's numbers, a rep target for your goal, a rest bar
  that vibrates and chimes, cardio with time and distance, photos and
  how-to in a sheet.
- **Your body:** an estimate of which muscles need rest, are recovering or
  are ready, drawn on a body map; the Today card warns when today's plan
  hits a muscle that still needs rest and suggests another plan.
- **Progress:** body weight over time, every exercise's journey (heaviest
  set, estimated one-rep max, records, pace for runs) and the workout
  history. "Getting stronger" compares you only with yourself.
- **876 exercises** from [free-exercise-db](https://github.com/yuhonas/free-exercise-db)
  (public domain) with two photos each, searchable in everyday words
  ("bicep", "quads").
- A short **guide** ("How training works") linked from the notes it explains.

<p align="center">
  <img src="docs/screenshots/fitness-progress.png" alt="Fitness progress: weight chart and logged exercises" width="88%">
</p>

### Game servers

<p align="center">
  <img src="docs/screenshots/games-home.png" alt="Game servers as tall covers with their state and players, beside Playing now and Recent activity" width="66%">
  <img src="docs/screenshots/games-home-phone-dark.png" alt="The game servers on a phone in dark mode" width="22%">
</p>

- **New server:** a three-step wizard (game, settings, review) installs the
  server as a ZimaOS app, so it also shows up on the ZimaOS dashboard.
  Home Tools follows it until players can join.

  | Game | Image | Notes |
  | --- | --- | --- |
  | Minecraft | `itzg/minecraft-server` | Vanilla, Paper, Purpur, Fabric, Forge or NeoForge; RCON set up for you |
  | Valheim | `lloesche/valheim-server` | BepInEx mods, world modifiers |
  | Terraria | `ryshe/terraria` or `jacobsmile/tmodloader1.4` | Vanilla or tModLoader (Workshop mod IDs) |
  | Project Zomboid | `danixu86/project-zomboid-dedicated-server` | Build 42, admin account, players over RCON |
  | 7 Days to Die | `vinanrra/7dtd-server` | LinuxGSM; name and password stay in `sdtdserver.xml` |
  | Enshrouded | `sknnr/enshrouded-dedicated-server` | Password, slots, one UDP port |

- **Every server:** state, start / stop / restart (with a confirm), uptime,
  who's online, joins and leaves, the live log. Servers you set up by hand
  work too; a server file with a typo is skipped and named, never crashing
  the other tools.
- **Minecraft:** players (online, whitelist, operators, banned) with faces,
  world controls (time, weather, difficulty, game rules), a console,
  plugins and mods from **Modrinth** filtered to the server's version and
  loader, datapacks, the resource pack, and `server.properties` as a form.
  "Who played most" reads the server's own saved logs.
- **Valheim:** admins, whitelist and bans by Steam profile link, BepInEx
  mods from **Thunderstore**, world and world modifiers.
- **Safe changes:** Home Tools only writes the add-on folders, people lists and settings
  files, copies what it replaces first (History → Undo), and never restarts
  a server on its own. Every action is recorded in `games/audit.jsonl`.
- **Your own art:** drop pictures into `data/games/art/` to replace any
  cover, banner, icon or ZimaOS app icon ([sizes](deploy/game-art.md)).
  Without them, Home Tools draws its own scenes.

### Discord bot

<p align="center">
  <img src="docs/screenshots/discord-bot.png" alt="The Discord bot page: today's persona, features with on/off switches and the slash commands" width="88%">
</p>

| Command | Who | What it does |
| --- | --- | --- |
| `/start` `/stop` `/restart` | Verified people | Starts, stops (saving the world first) or restarts a game server. One action per server every 2 minutes, shared by the three |
| `/whitelist add\|remove\|list` | Verified people | The Minecraft whitelist, or Valheim's permitted list (by SteamID64) |
| `/status [game] [region]` | Anyone | [Public incident reports and activity](tools/discord/COMPONENTS.md#public-service-status) for 15 games and platforms, with opt-in recovery DMs |
| `/avatar [member]` | Anyone | View a server or profile picture privately and open it at full size |
| `/teams` | Server members | Select 2–20 players, reshuffle two random sides and share without pinging |
| Apps → Quote | Server members | Preview a selected message with attribution and share in the same channel |
| `/sens` | Anyone | Compare 17 games and DPI settings privately, then share a conversion |
| `/blob` | Anyone (when on) | Preview a custom-color PNG or animated GIF, then share or cancel |

**Community privacy.** Leave live game activity off when the bot is also in
a community server. Its presence is shared across servers. Check existing
settings under Discord → Features → Status and keep household boards in
private channels. Only verified people see game server autocomplete.
Server power and whitelist changes are still public in the invoking channel,
so use those commands in private household channels.

Someone unverified who tries a verified command shows up under **People →
Asked for access**; tap Verify. People can also be found by name and picture.
The dashboard also has live **status boards** (one message per server,
kept up to date in a channel), a **Send** page to post a message or poll as
the bot, scheduled polls from question packs, an hourly custom status, and
a new name and color every day with a matching blob avatar. Every feature
has its own on/off switch. The bot needs no privileged intents.

### Chat (optional)

<p align="center">
  <img src="docs/screenshots/chat-confirm.png" alt="The chat answering about a game server and showing a Restart Vikings card with Cancel and Confirm" width="49%">
  <img src="docs/screenshots/chat-tags.png" alt="Typing @gam in the chat opens the tool menu with Games" width="49%">
</p>

A chat about Home Tools only, answered by
`qwen3:4b-instruct-2507-q4_K_M` running in **Ollama** on the server's GPU
(a GTX 1070 is enough). Nothing leaves the house and nothing is saved:
close the page and the conversation is gone.

- **Reads right away:** game servers, players, logs, who played most, the
  bot and who used which command, workouts, plans, weights and strength.
- **Changes wait for Confirm:** start / stop / restart / rename a server,
  Minecraft players and world, one `server.properties` setting, Valheim
  lists, sending a Discord message or poll, bot features and people,
  logging a weight, a routine day. The model only proposes; the server
  checks every value against live data and builds the card itself, and only
  the Confirm button runs it, once (cards expire after 10 minutes). The raw
  console, add-on installs and creating or removing servers are left out.
- **@ tool tags:** type `@` to point a message at one tool (`@games`,
  `@discord`, `@fitness`, also `@minecraft`, `@workout`, `@bot`…). The
  model then only sees that tool's actions, which makes a small model
  quicker and more accurate.
- **Voice** (off by default, per device): replies type out letter by
  letter with a soft, bubbly blip per letter, made in the browser.

Without `OLLAMA_URL` the chat isn't mounted and its shortcut is hidden
everywhere. Setup: [`deploy/README.md` → Chat](deploy/README.md#chat-optional).

## Stack

- **Backend:** Go (standard library first) serving a JSON API and the web apps, built into one binary
- **Frontend:** Svelte 5 + Vite + TypeScript, no SSR
- **Storage:** JSON files, written atomically
- **Deploy:** Docker image behind Caddy for HTTPS

Why each of these: [`docs/decisions/`](docs/decisions/).

## Run it locally

> **Needs** Go 1.27+, Node 24+ and pnpm 10.

```sh
pnpm --dir web install
go run ./cmd/fitness-import -data data/fitness -users data/users   # catalog + photos, ~30 s
```

| Command | Runs |
| --- | --- |
| `make run` | API on `:8080` (data in `./data`). One tool: `TOOL=fitness` (default), `games`, `discord`, `chat` or `tools` |
| `make web` | Fitness UI on <http://localhost:5173> (proxies the API) |
| `make web-games` | Games UI on <http://localhost:5174> |
| `make web-discord` | Discord settings on <http://localhost:5175> (bot needs `DISCORD_TOKEN`) |
| `make web-tools` | Tools home page on <http://localhost:5176> (no API) |
| `make web-chat` | Chat on <http://localhost:5177> (API needs `OLLAMA_URL`; see the Makefile) |

To try every tool at once, as on the server, run the built binary without
`-tool` and open `http://<tool>.localhost:8080` (browsers send
`*.localhost` to your machine):

```sh
make build && ./bin/home-tools -data data
```

Before committing:

```sh
make check
pnpm --dir web check
```

## Deploy

```
push to main  →  GitHub Actions runs checks  →  images published to GHCR  →  update the app on the server
```

Setup (HTTPS certificate, local DNS, ZimaOS apps, game servers, the
Discord bot, the chat's Ollama) and day-to-day tasks:
[`deploy/README.md`](deploy/README.md). Custom game pictures:
[`deploy/game-art.md`](deploy/game-art.md).

The Home Tools app reads these settings (all optional but `DOMAIN` in
production):

| Setting | For |
| --- | --- |
| `DOMAIN` | Only `<tool>.<DOMAIN>` is served (same domain as Caddy's) |
| `DISCORD_TOKEN` | The Discord bot |
| `ZIMAOS_USERNAME`, `ZIMAOS_PASSWORD` | Creating game servers as ZimaOS apps (or `games/zimaos-password.txt`) |
| `GAMES_ADDRESS` | The server's LAN IP, shown as "Join at" (and the ZimaOS address unless `ZIMAOS_URL` is set) |
| `GAMES_STORAGE` | Where new servers keep their files (default `/DATA/AppData`) |
| `OLLAMA_URL`, `OLLAMA_MODEL` | The chat (model default `qwen3:4b-instruct-2507-q4_K_M`) |

## Layout

```
cmd/home-tools/       the server: loads data, mounts tools, serves the apps
cmd/fitness-import/   imports the exercise catalog
internal/             shared Go: profiles (users), JSON files, HTTP helpers, host routing
tools/fitness/        fitness: model, rules, store, API
tools/games/          game servers: adapters per game, Docker + ZimaOS clients, Modrinth, Thunderstore, API
tools/discord/        Discord bot: commands, status boards, persona, settings API
tools/chat/           chat: Ollama client, tools over the other tools' APIs, confirm cards
web/packages/ui/      shared UI: tokens, styles, components, profiles
web/apps/fitness/     fitness web app (Svelte)
web/apps/games/       games web app (Svelte)
web/apps/discord/     Discord settings web app (Svelte)
web/apps/chat/        chat web app (Svelte)
web/apps/tools/       the Home Tools page (Svelte, no API)
web/DESIGN.md         UI rules: tokens, accessibility, shared pieces
deploy/               Docker, Caddy, ZimaOS app files
docs/                 decisions (ADRs), how to add a tool, screenshots
data/                 runtime JSON (not in git)
```

## Working on it

[`AGENTS.md`](AGENTS.md) is the guide for anyone (human or AI) changing the
code: principles, conventions, the decision log and current status. Each
tool has its own `AGENTS.md`.

Adding a tool? See [`docs/adding-a-tool.md`](docs/adding-a-tool.md).
