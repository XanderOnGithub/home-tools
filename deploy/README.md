# deploy

Runs home-tools on ZimaOS: three apps, from images GitHub Actions
publishes to GHCR on every push to `main` (decision #32,
`.github/workflows/images.yml`), plus a public socket-proxy image. The
server only pulls; it never builds.
- **home-tools** (`ghcr.io/xanderongithub/home-tools`, root `Dockerfile`,
  #31): the Go server with the UI built in. Data is a plain host folder
  mounted at `/data`, never inside the container.
- **caddy** (`ghcr.io/xanderongithub/home-tools-caddy`, `deploy/Dockerfile`,
  #8, #9): Caddy + Cloudflare DNS module, Caddyfile baked in. Terminates
  TLS on :443 with a Let's Encrypt wildcard certificate for `*.<domain>`,
  proven through Cloudflare's API, and proxies to home-tools on plain HTTP.
  Nothing is exposed to the internet: no ports forwarded.
- **docker-proxy** (`wollomatic/socket-proxy`, #37): gives the games tool
  a filtered Docker socket that only allows inspecting, reading logs of,
  starting, stopping and restarting containers.

Files: `zimaos-home-tools.yaml`, `zimaos-caddy.yaml`,
`zimaos-docker-proxy.yaml` (three ZimaOS apps: its importer keeps only one
service per app, so Caddy reaches home-tools through the host's :8080 and
the proxy shares its socket through `/run/home-tools-docker`),
`compose.yaml` + `.env.example` (one-file setup over SSH or for a local
test).

## Setup (once)
1. **Images public:** after the first workflow run, on GitHub → your
   profile → Packages → each image → Package settings → Change
   visibility → Public. (No secrets are in them; ZimaOS then needs no
   login.)
2. **Cloudflare token:** My Profile → API Tokens → Create Token →
   "Edit zone DNS" template, zone = your domain. Keep it separate from
   any other token (e.g. a DDNS updater's).
3. **Data:** copy your local `data/` folder's contents (`users/`,
   `fitness/`) into `Vault/Apps/HomeTools` over the network share.
   Or, over SSH, import the exercise catalog fresh (~30 s, ~100 MB):

       docker run --rm -v /var/lib/casaos_data/.media/Vault/Apps/HomeTools:/data \
         --entrypoint fitness-import ghcr.io/xanderongithub/home-tools \
         -data /data/fitness -users /data/users

4. **Install:** ZimaOS → App Store → Custom Install → Import, once per
   app: `zimaos-home-tools.yaml` with `DOMAIN` filled in (the same domain
   as Caddy's; without it the log warns and any domain is served), then
   `zimaos-caddy.yaml` with the domain and token filled in (keep that copy as the gitignored
   `zimaos-caddy.local.yaml`).
5. **Local DNS (UniFi):** Policy Table → DNS Record, type Host (A):
   `fitness.<domain>` → the server's LAN IP (likewise `games.`,
   `discord.`, `tools.`, and `chat.` if you set up the chat). Give the
   server a fixed IP.
   One record per tool (not a wildcard, so public subdomains like game
   servers still resolve normally).
6. **Check:** `sudo docker ps` (SSH needs sudo for Docker on ZimaOS);
   `sudo docker logs <caddy container>` shows "certificate obtained";
   open `https://fitness.<domain>` on a phone on the home Wi-Fi.

## Games (game server manager)
Once, over SSH and in ZimaOS:
1. Docker's group id: `stat -c %g /var/run/docker.sock`.
2. Import `zimaos-docker-proxy.yaml` with that number in `user:`.
3. Re-import (or edit) the Home Tools app from `zimaos-home-tools.yaml`:
   it now mounts `/run/home-tools-docker` and starts with `-docker …`.
4. The game containers' names: `sudo docker ps --format '{{.Names}}'`.
5. One file per server in `Vault/Apps/HomeTools/games/servers/`, then
   restart Home Tools:

       minecraft.json  {"id": "minecraft", "name": "Minecraft", "game": "minecraft", "container": "<name from step 4>"}
       valheim.json    {"id": "valheim", "name": "Valheim", "game": "valheim", "container": "<name from step 4>"}

   Players online (optional, see `tools/games/AGENTS.md`): add
   `"query": "<server IP>:<port>"`; for Minecraft also enable RCON in its
   `server.properties` and add `"rcon_password"`.

6. UniFi: DNS record `games.<domain>` → the server's LAN IP.
7. Check: `https://games.<domain>` shows both servers as Running or
   Stopped (not "Unavailable"), and a server's page shows its live log.

### Creating servers from Home Tools (decision #66)
"New server" installs Minecraft, Valheim, Terraria, Project Zomboid, 7 Days to Die
or Enshrouded servers as ZimaOS apps through
ZimaOS's own app API (the one its dashboard uses). Once:
1. In the Home Tools app's settings on ZimaOS, fill in `ZIMAOS_USERNAME`
   and `ZIMAOS_PASSWORD` (your dashboard sign-in) and `GAMES_ADDRESS`
   (the server's LAN IP; a `$` in the password must be written `$$`,
   because Compose reads `$` as a variable; or put the password as is in
   `Vault/Apps/HomeTools/games/zimaos-password.txt`, which wins and needs
   no escaping; the startup log shows `password_length` to check), and make sure it has
   `extra_hosts: host.docker.internal:host-gateway` (in
   `zimaos-home-tools.yaml`). Save; it restarts.
2. Check: `https://games.<domain>/new` shows the games, not "Creating
   servers is off". The log says `zimaos=true` at startup.
3. Create a test server. It appears on the ZimaOS dashboard as an app,
   with its files in `/DATA/AppData/<server>`; the wizard follows it until
   players can join (the first start downloads the game: minutes).
4. Forward only the game port on your router if friends outside your home
   should join; never the admin (RCON) port.

What each game asks for in the wizard, and what to know:

| Game | Asks | Notes |
| --- | --- | --- |
| Minecraft | Software (Vanilla, Paper, Purpur, Fabric, Forge, NeoForge), version, players, difficulty, mode, whitelist, ports, MOTD, seed | Gets a random RCON password; players, console and add-ons work right away |
| Valheim | World, password, community browser, crossplay, port | Mods (BepInEx) are a switch in the server's Settings |
| Terraria | Vanilla or tModLoader, world, size, difficulty, players, password, Workshop mods, port | Workshop mods only with tModLoader |
| Project Zomboid | Save name, starting rules, admin password, password, server browser, ports | RCON on 27015 (the image can't move it), random password, players over RCON |
| 7 Days to Die | Version (stable or experimental), nightly backups, restart if it crashes | Name, password and players stay in `sdtdserver.xml`; default ports, so one per machine |
| Enshrouded | Password, max players, port | One UDP port for game + query; files owned by user 10000 (Home Tools sets this up) |

Your own cover,
banner, icon and ZimaOS app icon for any game or server:
[`game-art.md`](game-art.md).

What gets recorded: `games/audit.jsonl` in the data folder, one line per
create, remove, start, stop, restart, rename and console command.

### Minecraft players, world, add-ons and settings (decisions #69, #70)
A Minecraft server with RCON gets Players (online, whitelist, operators,
banned) and World cards on its page; those changes go through RCON, like
typing in the console. The Add-ons tab (plugins or mods from Modrinth,
datapacks, the resource pack) and the Settings tab (`server.properties`)
change the server's files: only the plugins/mods folder,
`<world>/datapacks` and `server.properties`, each change backed up first
(History → Undo), and they apply when **you** restart the server. To give
Home Tools the files:
1. In the Home Tools app on ZimaOS, add a volume: host `/DATA/AppData`,
   container `/DATA/AppData` (it's in `zimaos-home-tools.yaml`). Servers
   made in Home Tools then work with nothing else to set.
2. A server you set up by hand, wherever its files live (e.g.
   `/media/Vault/Servers/Paper`): add one more bind mount to the Home
   Tools app, host = the folder that holds its `server.properties`,
   container = any path, e.g. `/minecraft`. Then add
   `"files": "/minecraft"` (the container side) to
   `games/servers/<id>.json` and restart Home Tools (not the game).
   Keep the JSON valid (no comma after the last line); a file that
   doesn't load is skipped and named on the games page.
Read-only mounts work for everything but Add-ons and Settings, which then
show what's there and say the folder is read-only. Without the folder,
the page still shows the whitelist and every action works; operators and
bans say what's missing.

### Valheim people, mods and settings (decision #72)
Mount the Valheim server's config folder (the one with `adminlist.txt`,
`worlds_local` and, with mods on, `bepinex`) into the Home Tools app,
read-write, e.g. host `/media/Vault/Servers/Valheim/Config` → container
`/valheim`, and add `"files": "/valheim"` to `games/servers/<id>.json`
(a server with `permitted_list` already set works without it). Then the
server page has People (admins, whitelist, bans), Mods (Thunderstore) and
Settings. Settings (mods on, world, world modifiers) change the Valheim
app in ZimaOS and need the ZimaOS sign-in (`ZIMAOS_USERNAME`); saving
them restarts the server, after asking, and keeps a copy to undo.

## Chat (optional)
Once:
1. ZimaOS App Store → "Ollama (Nvidia GPU)". In its settings set
   `OLLAMA_KEEP_ALIVE=2m` (frees the GPU for Jellyfin two minutes after the
   last message), `OLLAMA_CONTEXT_LENGTH=6144`, `OLLAMA_KV_CACHE_TYPE=q8_0`,
   `OLLAMA_FLASH_ATTENTION=1`, `OLLAMA_MAX_LOADED_MODELS=1`.
2. Pull the model once: `docker exec -it <ollama container> ollama pull
   qwen3:4b-instruct-2507-q4_K_M` (about 2.5 GB). Check it runs on the GPU
   with `ollama ps` (100% GPU).
3. Home Tools app → settings: `OLLAMA_URL` = `http://<server LAN IP>:11434`
   (and `OLLAMA_MODEL` to try another model). Save; the app restarts.
4. UniFi: DNS record `chat.<domain>` → the server's LAN IP.
5. Open `https://chat.<domain>`. If the model isn't reachable, the page
   says why. Without `OLLAMA_URL` the Chat shortcut is hidden everywhere.

Using it: anything that changes something (a restart, a whitelist, a
Discord message, a weight) shows a card with **Cancel** and **Confirm**;
nothing happens until Confirm is pressed, and a card expires after 10
minutes. Type `@` to aim a message at one tool (`@games`, `@discord`,
`@fitness`), which helps the small model pick the right action. **Voice**
(top right) turns on the letter-by-letter blips on that device. Nothing is
saved: the conversation lives in the open page only. The first message
after a quiet spell takes a few seconds while Ollama loads the model back
onto the GPU (`OLLAMA_KEEP_ALIVE=2m`).

## Discord bot
Once:
1. <https://discord.com/developers/applications> → New Application (the
   name is only a fallback; the bot renames itself per server daily) →
   Bot → Reset Token, copy it. Leave every "Privileged Gateway Intent"
   off: the bot needs none.
2. ZimaOS → Home Tools app → settings: environment `DISCORD_TOKEN` = the
   token. Save (the app restarts). Never put the token in a file in git.
3. UniFi: DNS record `discord.<domain>` → the server's LAN IP.
4. Open `https://discord.<domain>`: it should say "Connected as …". Use
   "Add to a Discord server" there (only the permissions it needs).
5. Pick the status channels on that page. Verify the people who may run
   `/start`, `/stop`, `/restart` and `/whitelist`: search them by name
   under People, or wait until they try a command and tap Verify under
   "Asked for access". The three power commands share a 2-minute cooldown
   per server, and a server that's already starting or stopping says so.
6. Valheim whitelist (optional): mount the folder holding the Valheim
   server's `permittedlist.txt` into Home Tools, read-write (the
   commented volume in `zimaos-home-tools.yaml`; the folder, not the
   file), then add `"permitted_list": "/valheim/permittedlist.txt"` to
   `games/servers/valheim.json` and restart Home Tools. The game reads
   the list when it starts, so additions apply after a restart.

Features (poll, `/blob`) are switched on in the page's Features tab.
The poll needs "Send Polls" and `/blob` "Attach Files" in their
channels: both are in the invite link; a bot invited before they were
added may need them given to its role in Discord's server settings.

Check the log after the first start (`sudo docker logs <home-tools>`):
"discord connected", then "discord persona" per server. If the avatar
was refused, the log says so and the bot keeps a still image or just
the nickname.

## After updating to the security release (decision #48)
Once: ZimaOS → Home Tools app → settings: environment `DOMAIN` = your
domain (e.g. `example.com`, no `*.`), same as Caddy's. The log then says
`domain=example.com` on start, and `/healthz` answers `ok <commit>`
(which build is running). `https://<tool>.<domain>` keeps working; only
other names get "no tool here".

## Tools home page
Once: UniFi DNS record `tools.<domain>` → the server's LAN IP, then
bookmark `https://tools.<domain>`. It links to every tool on the same
domain; new tools show up there after an update.

## Update
Merge to `main` → wait for the "images" workflow (GitHub → Actions) →
update the app in ZimaOS (pulls `latest`). Data is untouched. To roll
back, set the image tag to an older `sha-<commit>`.

### Manual update without GitHub Actions

For the Intel/AMD ZimaOS server, build on your PC with Git Bash and
Docker Desktop in Linux container mode. This replaces only Home Tools.
Caddy, the socket proxy, your mounted data and the Discord token stay put.
No local Go, Node or pnpm installation is needed.

1. Check out the commit you want. For a normal update, run `git switch main`
   and `git pull --ff-only`. To test a branch, check out that branch instead.
   Keep your working tree clean. The script sends only files from the Git commit.
2. In the repo, run `bash deploy/manual-release.sh` for a local build.
   This runs the Go checks with race detection, the vulnerability scan,
   Svelte and TypeScript checks, and the production build. It stops on error.
3. To publish, sign in once to GHCR. Use a short-lived
   [classic GitHub token with write:packages](https://github.com/settings/tokens/new?scopes=write:packages)
   as the password at Docker's prompt. Keep the token out of commands and files.

   ```bash
   docker login ghcr.io -u XanderOnGithub
   bash deploy/manual-release.sh --push
   ```

   The publish command runs the checks too, so you can skip step 2. It
   pushes a public `manual-amd64-<full commit>` tag to your existing package.
   It leaves the multi-platform `latest` and `sha-…` tags alone. If login fails,
   check the token's expiry and package write access. Use `docker logout ghcr.io`
   on a shared machine.
4. Record the running commit from `https://tools.<domain>/healthz` and the
   current image tag. Back up the data folder before switching. In ZimaOS
   edit the existing Home Tools app's image to the exact reference printed
   by the script. If the form splits out the tag, put only the part after
   the colon in Tag. Keep all environment variables, mounts, command and
   ports. Save and pull the new image. Expect a brief reconnect.
5. Check that `/healthz` matches the printed commit and the Discord page
   shows the bot online. Smoke-test [the cards](../tools/discord/COMPONENTS.md).
   Future updates use another manual tag, or switch back to `latest` once
   Actions publishes the desired version.

**Rollback.** Restore the previous manual tag or the previous CI build's
`sha-<full commit>` and verify health again. Discord's V2 flag is permanent
per message. If reverting to an embed-only bot, record the server/channel
pairs, delete the converted board messages in Discord and restart the old
bot so it recreates them. Their message links will change. No edits to
`state.json` are needed.

## Fix exercise metrics after an import-rule change
When a release changes how imported exercises are tracked (e.g. planks
timed, runs with distance), existing exercises keep their old metrics
until you re-apply the rules. Over SSH:

    # 1. Stop the Home Tools app in ZimaOS (it only reads files at startup).
    # 2. Re-apply the rules (only metrics change; prints each fix):
    sudo docker run --rm -v /var/lib/casaos_data/.media/Vault/Apps/HomeTools:/data \
      --entrypoint fitness-import ghcr.io/xanderongithub/home-tools \
      -data /data/fitness -users /data/users -images=false -fix-metrics
    # 3. Start the app again.

An exercise whose logged sets wouldn't fit the new metrics is kept as is
and reported ("kept …").

## Gotchas
- Phones must use the UniFi box for DNS: turn off Android "Private DNS";
  iCloud Private Relay may bypass it in Safari. A VPN on the phone (e.g.
  Google One VPN) sends DNS elsewhere too: "This site can't be reached"
  while `http://<server IP>:8080/healthz` answers means the VPN is on.
- Keep the Caddy data folder: deleting it means re-issuing certificates
  (Let's Encrypt has rate limits).
- The containers run as root so they can write to the CasaOS folders.
- home-tools picks the tool by subdomain, so `http://<server IP>:8080`
  answers 404 ("no tool here"); `/healthz` works on the IP. To debug
  without Caddy: `curl -H "Host: fitness.<domain>" http://<server IP>:8080/`.
