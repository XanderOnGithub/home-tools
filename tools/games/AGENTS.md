# Games tool: agent guide

Game server manager at `games.<domain>`: status, start/stop/restart and
live logs for the household's Minecraft and Valheim servers, which run as
Docker containers on the home server (decision #37, ADR 0011). Read the
root `AGENTS.md` first; this file is what's specific to games.

## Where things are
| File | What |
|---|---|
| `model.go` | `Server` (`id, name, game, container`), `Game` enum, `Validate`. |
| `store.go` | Loads `data/games/servers/*.json` at startup (a file that doesn't load is skipped and listed by `Broken`, #71); `SaveServer`. |
| `docker.go` | Docker Engine API client: plain `net/http` over a unix socket, API `v1.41`; `Inspect`, `Do` (start/stop/restart), `Logs` (follow), `LogsSince` (timestamped, no follow) (+ `demux` for Docker's multiplexed stream). |
| `players.go` | Who's online: Minecraft over RCON (`list uuids`, falls back to `list`); Valheim's slots over A2S; Project Zomboid over RCON (`players`); Enshrouded over A2S. Terraria and 7 Days to Die come from the log (`activity.go`). |
| `activity.go` | Joins/leaves and Valheim's online players, parsed from the Docker log on demand (#40). |
| `console.go` | Minecraft console + whitelist over RCON (#41): the routes the Discord bot uses. |
| `minecraft.go` | Minecraft control (#69): reads ops/whitelist/bans/`server.properties` from the server's folder (#68, never writes), world settings over one RCON login, player actions and world changes as RCON commands, renaming. |
| `modrinth.go` | Modrinth API v2 client (#70): search, versions, projects, files by hash, updates, verified downloads (only `cdn.modrinth.com`, ≤ 256 MB, hash checked), cached icons. |
| `platform.go` | Which software (Paper, Purpur, Fabric…) and Minecraft version a server runs, from managed settings or folder clues + `logs/latest.log`. |
| `content.go` | Installed add-ons: plugins/mods, datapacks, the resource pack, matched to Modrinth by SHA-1 (cached by size + mtime). |
| `content_change.go` | Search, install (+ dependencies), update, remove; `change` wraps every write (writable check, one at a time, backup, audit, restart-needed flag). |
| `backup.go` | Backups of every file a change replaces or adds (`data/games/backups/<server>/<time>/`, 30 kept) and restoring one (Undo). |
| `properties.go` | `server.properties` as a form: known fields, locked and secret keys, an editor that rewrites only changed lines and keeps comments, Java properties escaping. |
| `valheim.go` | Valheim (#72): the config folder, admin/ban/permitted lists (edited through `change`), worlds, the image's world backups (download). |
| `steam.go` | Steam names and pictures from public profile pages (no key), cached; resolving pasted links and custom URLs to SteamID64s. |
| `thunderstore.go` | Thunderstore client: the v1 listing streamed into a small in-memory index (6 h), search, downloads and icons from thunderstore.io only. |
| `mods.go` | Valheim mods: installed (`bepinex/plugins`), search, install with dependencies (zip checked before anything is written), update, remove. |
| `appsettings.go` | The ZimaOS app's settings for Valheim (mods on, world, modifiers): read from the compose project, applied with a copy kept, Undo. Applying restarts the server. |
| `permitted.go` | Valheim's whitelist: edits `permittedlist.txt` in place (atomic replace, comments and file mode kept) (#42). |
| `art.go` | Server art (#58): covers and icons dropped into `data/games/art/`, looked up per server then per game. |
| `adapter.go` | Game adapters (#66): `Adapter` (`Info`, `Fields`, `Build`), the `adapters` registry, the field schema the wizard draws, `checkValues` (strict, like JSON bodies). |
| `adapter_minecraft.go`, `adapter_valheim.go`, `adapter_terraria.go`, `adapter_zomboid.go`, `adapter_7dtd.go`, `adapter_enshrouded.go` | One per game: catalog entry, settings, the container they become (`itzg/minecraft-server`, `lloesche/valheim-server`, `ryshe/terraria:vanilla-latest` or `jacobsmile/tmodloader1.4`, `danixu86/project-zomboid-dedicated-server`, `vinanrra/7dtd-server`, `sknnr/enshrouded-dedicated-server`), the log line that means "ready". A `Build` may also set a `Command`, `Console` (tty + stdin, Terraria) and an `Owner` (folders made and chowned before the first start, Enshrouded runs as 10000). (#73) |
| `zimaos.go` | ZimaOS app API client (sign-in, list/install/uninstall apps); the endpoint list is in its doc comment. |
| `deploy.go` | `Deployer`: checks a request (fields, game rules, names, ports), writes the compose file (JSON = YAML), installs it, registers the server, waits until it runs and is ready; removing. |
| `manage.go` | HTTP routes for the catalog, check, deploy jobs, discovery and removing. |
| `audit.go` | `audit.jsonl`: one line per management action. |
| `playtime.go` | Minecraft playtime over days from `logs/latest.log` + the rolled `*.log.gz` (#77). |
| `heads.go` | Minecraft faces: Mojang profile → skin → 8×8 face + hat, cached. |
| `rcon.go` | Minecraft RCON client (Source RCON protocol over TCP). |
| `a2s.go` | Steam A2S query client (UDP), as Valheim answers it. |
| `handlers.go` | HTTP API, incl. the SSE log stream. `serverView` is what browsers see (no password, no query address). |
| `snapshot.go` | Stale-while-revalidate cache of all server views, so `GET /api/servers` answers instantly. |
| `*_test.go` | Rules, store, demux, RCON, A2S, log parsing, heads (fake Mojang), and every handler against fakes. |
| `fuzz_test.go` | Fuzz tests for every parser of outside bytes (RCON, A2S, `list`/whitelist replies, log lines, demux). `make check` runs the seeds; search longer with `go test ./tools/games -fuzz FuzzA2S -fuzztime 30s`. Finds land in `testdata/fuzz/` (#48). |

UI: `web/apps/games` (Svelte, on `@home-tools/ui` incl. the shared
`AppShell`): `features/servers/` has the API module, `server-list` (home:
a grid of covers), `server-card` (tall cover with state and players over
it, name and details under it; the whole card links to the server page),
`game-cover` (the dropped-in cover, or a drawn scene per game), `server-menu` (⋯ popover: Start or Stop, Restart;
confirm dialog), `server-page` (header + players + log), `player-list`,
`server-status`, `game-icon`, `activity-list` (joins/leaves by day), `console-view` (Minecraft commands), `log-view` (SSE client), `live-servers` (one
shared list for every page, polled every 5 s while visible, so moving
between pages never refetches).

`features/minecraft/` is Minecraft control (#69): `minecraft-control`
(the Players card: tabs, add box, whitelist switch; owns the overview),
`player-row` (face, badges, ⋯ actions), `world-controls` (the World card,
drawn by the server page beside the players), `reason-dialog` (kick/ban).
`servers/rename-dialog` renames a server (⋯ menu → Rename…).
`servers/broken-servers` warns about server files that didn't load (#71).

`features/valheim/` is #72: `valheim-players` (People card on the
overview), `mods-page` (Installed / Find more / History),
`valheim-settings` (app settings with Save and restart, worlds, world
backups, settings history).

`features/addons/` is #70: `server-tabs` (Overview · Add-ons · Settings,
Minecraft only), `addons-page` (Installed / Find more / History),
`settings-page` (`server.properties` form + save bar), `restart-banner`
(changes apply on restart; a confirmed Restart now), `addon-icon`.

`features/new-server/` is the New Server wizard (#66): `new-server-page`
(steps Game → Settings → Review, then progress), `game-picker` (catalog),
`settings-form` (drawn from the adapter's fields; "Advanced" closed),
`deploy-progress`, `remove-server` (server page, managed servers only),
`found-on-zimaos` (discovery list on the home page).

## Creating servers (decision #66)
Home Tools installs new servers as **ZimaOS apps** through ZimaOS's app
API (`zimaos.go`), so they stay visible and manageable on the ZimaOS
dashboard; Docker (through the proxy) is still how it watches and
starts/stops them. Environment (all in `deploy/zimaos-home-tools.yaml`):

| Variable | Default | |
|---|---|---|
| `ZIMAOS_USERNAME`, `ZIMAOS_PASSWORD` | (none: creating is off) | a ZimaOS dashboard account; `<data>/games/zimaos-password.txt` (one line) wins over the variable. Startup logs the password's length and `$` count, never the password. |
| `ZIMAOS_URL` | `http://<GAMES_ADDRESS>`, else `http://host.docker.internal` | the ZimaOS dashboard's address (host.docker.internal needs `extra_hosts: host.docker.internal:host-gateway`) |
| `GAMES_STORAGE` | `/DATA/AppData` | new servers' files: `<storage>/<id>/…` (ZimaOS's own app folder) |
| `GAMES_ADDRESS` | (none) | what players type; shown as "Join at" |

Rules that keep it safe without logins (#10):
- Browsers send `{game, values}` only. The compose file is built here from
  the adapter: fixed image, ports from number fields (1024–65535), bind
  mounts only under `GAMES_STORAGE/<id>`. Unknown setting keys are refused.
- IDs come from the name (`slug`), never reuse an existing server, ZimaOS
  app or container name; ports are checked against managed servers here and
  against every ZimaOS app by ZimaOS (`check_port_conflict`).
- New Minecraft servers get a random RCON password (stored like any
  `rcon_password`) and `query: <GAMES_ADDRESS>:<rcon port>`
  (`host.docker.internal` when it's unset).
- Removing needs the server's exact name in the body; files are kept unless
  `delete_files` (ZimaOS's `delete_config_folder`, which deletes
  `/DATA/AppData/<app>`). The server file is archived, not deleted (#16).
- Servers are registered right after ZimaOS accepts the app, before the
  image download, so a restart of Home Tools mid-way never loses one.

**Adding a game:** write `adapter_<game>.go` (an `Adapter`), add it to
`adapters`, add its `Game` constant to `AllGames`, and a cover/icon in the
UI (`game-cover`, `game-icon`). Players, console and whitelist are still
per-game code in `handlers.go`/`players.go` until adoption (phase 2)
moves them into adapters as optional capability interfaces.

## Configuration
One file per server in `data/games/servers/<id>.json`:

    {"id": "minecraft", "name": "Minecraft", "game": "minecraft", "container": "<docker ps name>",
     "query": "192.168.3.3:25575", "rcon_password": "<server.properties rcon.password>"}
    {"id": "valheim", "name": "Valheim", "game": "valheim", "container": "<docker ps name>",
     "query": "192.168.3.3:2457", "permitted_list": "/valheim/adminlist/permittedlist.txt"}

`container` must be a valid Docker name (it goes into API URLs). `query`
(optional) is where to ask who's online, as seen from the Home Tools
container: Minecraft's RCON port (needs `enable-rcon=true` and a password
in `server.properties`, and `rcon_password` here), Valheim's Steam query
port (game port + 1; only for the slot count, players come from its log).
`files` (optional, Minecraft) is the folder holding `server.properties`
as the Home Tools container sees it (#68); servers Home Tools created
default to `<managed.storage>/data` (the Home Tools app mounts
`/DATA/AppData` at the same path). Read for operators, whitelist,
bans and the whitelist switch; written only by Add-ons and Settings
(#70: plugins/mods folder, `<world>/datapacks`, `server.properties`,
each change backed up first), which need the mount read-write. `permitted_list` (optional, Valheim) is the game's `permittedlist.txt` as
the Home Tools container sees it: mount the **folder** that holds it (a
single bind-mounted file can't be replaced atomically), read-write. The
path must be absolute and end in `permittedlist.txt`, so the API can never
rewrite any other file. The password and address never leave the server
(`serverView`). The server reads these files at startup; there's no
editor in the UI yet (`PUT /api/servers/{id}` works).

## Art (covers and icons)
Drop pictures into `data/games/art/` (create it; no restart needed):

    minecraft.jpg          cover for every Minecraft server (tall, 3:4 looks best)
    valheim.jpg            cover for every Valheim server
                           (also terraria, zomboid, 7dtd, enshrouded: the game IDs)
    summercraft.png        this server's own cover; beats the game's
    minecraft-icon.png     square icon (server page header); <id>-icon.* works too

`.webp`, `.jpg`, `.jpeg` or `.png`. Servers without one show a drawn
scene. Official game art is for your own server; it's not in the repo.
Games also have `<game>-banner.*` (the catalog's 3:2 picture) and
`<game>-app.*` (the ZimaOS app icon, served at
`/api/games/<game>/art/app` and used when `DOMAIN` is set). Every slot
with its size: `deploy/game-art.md`.

## Docker access
- The server talks to Docker only through the socket proxy
  (`deploy/zimaos-docker-proxy.yaml`): it allows `GET
  /v1.41/containers/<name>/(json|logs)` and `POST …/(start|stop|restart)`,
  nothing else. A new Docker call means widening that allowlist on purpose.
- `-docker <socket>` points at the proxy's socket. Without it (local dev),
  servers are listed as "Docker isn't connected" and actions answer 503.
- Stop and restart pass `t=60`: Docker waits up to a minute for the game
  to save its world before killing it. The HTTP request waits with it.

## API
| Method + path | Does |
|---|---|
| `GET /api/servers` | Every server + live `state` (`running`, `status`, `started_at`) or an `error` worded for people, and for running ones: `players` (`online`, `max` (0 = unknown), `names`; Minecraft needs a `query`) or `players_error`, plus `activity` (joins/leaves, newest first, ≤ 50; also kept for stopped servers). Served from a snapshot (instant); a snapshot older than 4 s triggers one background refresh (Docker 3 s, games 1 s, log read 5 s timeouts), so data lags by at most one poll. Only the first request after startup or a config change waits. |
| `PUT /api/servers/{id}` | Create or replace a server's config (`httpx.PutByID`). |
| `POST /api/servers/{id}/{start\|stop\|restart}` | Do it; answers with the new state. 409 = an action is already running on that server (one at a time, from any client); meanwhile the list shows it as `busy`. 502 = Docker refused / no such container; 503 = Docker not connected. |
| `GET /api/servers/{id}/heads/{name}` | A Minecraft player's face, 8×8 PNG (1-day cache); 404 when there's none. Only players RCON has listed. |
| `POST /api/servers/{id}/console` | Minecraft: `{"command": "say hi"}` → `{"output": "…"}` (§ codes removed; leading `/` fine; no line breaks). 409 = RCON not set up, 502 = game unreachable. |
| `GET /api/servers/{id}/whitelist` | `{"players": [...]}`: Minecraft names, or Valheim SteamID64s. 409 = not set up (`query` / `permitted_list`). |
| `PUT` / `DELETE /api/servers/{id}/whitelist/{player}` | Add / remove. Minecraft: `{"output"}` is the game's own answer ("Added Steve to the whitelist", "That player does not exist"); 400 = not a valid username. Valheim: `{player}` is a SteamID64 (400 otherwise); `{"output", "restart_needed": true}`: Valheim reads the list at start. |
| `GET /api/servers/{id}/minecraft` | Minecraft overview: `files` (folder readable) + `files_hint`, `live` (RCON answered), `whitelist {enabled (null = unknown), players}`, `ops`, `bans` (`null` = unknown: no folder), `world {difficulty, time (-1 = unknown), rules [{key, label, kind, value}]}` while live. Players: `{name, uuid, level, reason, by, since, expires}`. |
| `POST /api/servers/{id}/players/{player}` | `{"action": "op"\|"deop"\|"whitelist"\|"unwhitelist"\|"ban"\|"pardon"\|"kick"\|"gamemode", "reason"?, "mode"?}` → `{"output"}` (the game's words). Reason: one line, ≤ 100. |
| `POST /api/servers/{id}/minecraft` | Exactly one of `{"whitelist": bool}`, `{"difficulty"}`, `{"time": "day"\|"noon"\|"night"\|"midnight"}`, `{"weather": "clear"\|"rain"\|"thunder"}`, `{"rule": {key, value}}` (only the rules in `mcRules`), `{"save": true}` → `{"output"}`. |
| `GET /api/servers/{id}/content` | Add-ons (#70): `platform {software, version, kind, folder, loaders}`, `files`/`files_hint`, `writable`/`writable_hint`, `items [{kind, file, size, project?, version?, update?}]`, `resource_pack`, `modrinth_error`, `restart_needed`. 409 + hint = no folder. |
| `GET /api/servers/{id}/content/search` | `?kind=plugin\|mod\|datapack\|resourcepack&q=&offset=` → `{hits [{…, installed}], total, platform}`. 502 = Modrinth unreachable. |
| `POST` / `DELETE /api/servers/{id}/content` | `{kind, project, version?}` installs (+ required dependencies, older file of the same project replaced) / `{kind, file}` removes (moved into the backup). 409 = folder read-only or no version for this server. |
| `POST /api/servers/{id}/content/update` | `{kind, file}` → the newest compatible version replaces it. |
| `GET` / `PUT /api/servers/{id}/properties` | `{fields [{key, label, group, kind, value, options, min, max, locked, help}], other, writable, writable_hint}` / `{values: {key: value}}` (locked keys refused, secrets blank in GET). |
| `GET /api/servers/{id}/backups`, `POST …/backups/{backup}/restore` | Change history (newest first) / Undo one (itself backed up). |
| `GET /api/modrinth/icon?u=` | A Modrinth project icon, fetched by the server and cached (browsers never call Modrinth). |
| `GET /api/servers/{id}/valheim` | Valheim: `files`/`files_hint`, `writable`, `lists {admins, banned, permitted: [{id, name?}]}`, `worlds [{name, size, modified}]`, `backups [{file, size, modified}]`, `restart_needed`. |
| `PUT` / `DELETE /api/servers/{id}/valheim/lists/{admins\|banned\|permitted}/{steamid}` | Add / remove (backed up; applies on restart). |
| `GET /api/servers/{id}/valheim/backups/{file}` | Download one of the image's world backups. |
| `GET` / `PUT /api/servers/{id}/valheim/settings`, `POST …/settings/{copy}/undo` | The app's settings `{mods, world, preset, modifiers, keys}` + history; saving or undoing **restarts** the server (ZimaOS recreates it). 409 = no ZimaOS sign-in or no app runs the container. |
| `GET /api/servers/{id}/mods`, `GET …/mods/search?q=&offset=`, `POST …/mods {package}`, `DELETE …/mods {file}` | Valheim mods (Thunderstore). 502 = Thunderstore unreachable. |
| `GET /api/thunderstore/icon?u=`, `GET /api/steam/resolve?q=`, `GET /api/steam/{steamid}/avatar` | Icons and Steam lookups through the server. |
| `GET /api/broken-servers` | Server files that didn't load at startup: `[{file, error}]` (#71). |
| `PUT /api/servers/{id}/name` | `{"name"}` (1–40 characters): Home Tools' name only; answers with the view. |
| `GET /api/catalog` | Games that can be created, each with its fields (`key, label, kind, default, options, min, max, advanced, …`), and `ready`/`reason`/`storage`. |
| `POST /api/deploy/check` | `{game, values}` → `{server_id, rows}` for the review step; ZimaOS validates it (dry run). 400 = a setting (message says which) or ZimaOS refused (e.g. port in use); 502 = ZimaOS failed; 503 = creating is off. |
| `POST /api/deploy` | Same body; 202 + a job `{id, server_id, steps[{label, state, detail}], done, error}`. |
| `GET /api/deploy/{job}` | The job's progress (kept in memory for an hour after it finishes). |
| `GET /api/discovered` | ZimaOS apps running a known game image that Home Tools doesn't manage (`[]` without ZimaOS). Read-only. |
| `DELETE /api/servers/{id}` | `{"confirm": "<exact name>", "delete_files": false}` → 204. Only servers with `managed`. |
| `GET /api/servers/{id}/audit` | Its last 50 audit entries, newest first. |
| `GET /api/servers/{id}/playtime?days=30` | Minecraft: who played in the last 1–90 days (total time, sessions, last seen, online now) + the latest joins and leaves, from its saved logs. |
| `GET /api/servers/{id}/logs` | Server-Sent Events: the last 200 lines, then live. `data:` = one line; `event: end` = the container stopped; `event: failure` = a message. |

## For the Discord bot (#41, #42)
No login: the bot (`tools/discord`, ADR 0012) calls these over HTTP
(normally this same server on localhost), and decides itself which
Discord users may use which. It relies on the 409 for a busy server and
on `busy` + `whitelist` in the list. Stable routes:
`POST /api/servers/{id}/restart` (any game; waits up to a minute),
`GET/PUT/DELETE /api/servers/{id}/whitelist[/{player}]` (Minecraft names,
Valheim SteamID64s) and `POST /api/servers/{id}/console` (Minecraft), `GET /api/servers` (status,
players). Errors are `{"error": "…"}` worded for people, safe to show.
Routing is by Host header (`internal/hostroute`): call
`https://games.<domain>/api/...`, or plain HTTP to port 8080 with
`Host: games.<domain>`. A bare IP gets 404.

## Gotchas
- **SSE event names:** never send `event: error`; `EventSource` uses that
  name for its own connection errors. Ours is `failure`.
- **Reconnects repeat the tail:** each (re)connect starts with the last 200
  lines again, so the UI clears its lines on open.
- **Logs end when the container stops**; the UI offers "Reconnect", and the
  server page reconnects by itself after an action.
- **Testing without a server:** `make run TOOL=games` + `make web-games`
  shows the UI with "Docker isn't connected". For a full flow, point
  `-docker` at a fake Docker API on a unix socket (see `games_test.go`'s
  `fakeDocker` for the endpoints it needs).
- **Never make the list wait on games:** a game that doesn't answer costs
  its whole query timeout. That's why the list comes from the snapshot
  and lookups happen in the background.
- **Activity is log-derived (#40):** joins/leaves are parsed from lines
  since the last read (`activity.go` has the exact formats). It resets
  when the container restarts and is rebuilt from the container's start
  after Home Tools restarts; Docker log rotation can drop old lines.
  Valheim's join/leave lines were checked against the real server's log;
  "Connections 0" clears anyone missed. Use made-up names in tests and docs.
- **Heads call Mojang** (`sessionserver.mojang.com`, `textures.minecraft.net`)
  from the server, never from browsers. Offline-mode servers get no heads.
- **Add-ons and settings never restart a server** and only touch the
  plugins/mods folder, `<world>/datapacks` and `server.properties`; each
  change is backed up first (`backup.go`). Keep it that way: Xander's
  live Paper server must never break because of Home Tools.
- **Valheim app settings restart the server**: ZimaOS recreates the
  container on `PUT /compose/{id}`. Only ever on an explicit, confirmed
  "Save and restart"; never as a side effect. The PUT body is the
  compose project as ZimaOS listed it, with only the environment
  changed; verified against a fake, not yet against a real ZimaOS.
- **Thunderstore and Steam can't be reached from the agent sandbox**
  either; tests use fakes (`mods_test.go`, `valheim_test.go`).
- **Modrinth can't be reached from the agent sandbox**: tests use a fake
  (`content_test.go`). Its limit is 300 requests a minute; the
  User-Agent stays generic (no names or contact details).
- **RCON is a password-protected admin port:** reachable from the LAN is
  fine, never forward it on the router.
- **ZimaOS API is CasaOS's**: login token in `Authorization` as is (no
  "Bearer"), 3 h, re-signed-in on a 401. Install/uninstall return before
  the work is done (the deployer polls Docker). Compose bodies are JSON
  sent as `application/yaml`. Verified against the published OpenAPI spec
  and CasaOS's source, not yet against a real ZimaOS: if an install is
  refused, ZimaOS's message is shown as is.
- **Never write a game's files to change it while it runs**: Minecraft
  keeps ops/whitelist/bans in memory and overwrites the files. Changes go
  through RCON (#69); the game saves the files itself.
- **Later (scope, not built):** plugins and mods (Modrinth), a
  server.properties editor, datapacks and resource packs, then Valheim,
  then more games (root AGENTS.md §5).
