# 0013. New game servers are created as ZimaOS apps

- Status: Accepted, 2026-11-29 (log #65, details #66)

## Context
Setting up a Minecraft or Valheim server meant writing a compose file in
ZimaOS's Custom Install form, then a server file for Home Tools by hand.
Xander's spec asks Home Tools to create servers itself while ZimaOS stays
the host: servers must remain visible and manageable on its dashboard,
and no second orchestration system should appear. ZimaOS (built on
CasaOS) has an app management API, the one its dashboard uses:
`POST /v2/app_management/compose` installs a compose file (with a dry
run and a port conflict check), `DELETE …/{id}` uninstalls, and a JWT
from `POST /v1/users/login` authorizes calls from other containers.

## Decision
Home Tools installs new servers through that API, signing in with a
ZimaOS account given in its environment. The compose file is built on
the server from a **game adapter** (image, settings, ports, folders,
readiness line); browsers only choose a game and its settings. Docker,
through the existing socket proxy (ADR 0011), still watches the
container, starts and stops it, and reads its logs. Servers created this
way are registered in `games/servers/` like any other, with a `managed`
block naming their app.

## Consequences
- Servers show up on the ZimaOS dashboard with their own icon and can be
  managed there too; uninstalling there or here both work.
- Home Tools holds a ZimaOS password (environment only, never in files
  or responses). The API is undocumented beyond its OpenAPI spec, so a
  ZimaOS update can break it; errors carry ZimaOS's own message.
- No YAML dependency: the compose file is JSON, which is valid YAML.
- A new game is a new adapter file.

## Rejected
- **Create containers through the Docker API**: ZimaOS would list them
  only as loose containers, not apps, and the proxy would need create
  rights (far wider than start/stop).
- **Write compose files into ZimaOS's folders**: undocumented, and ZimaOS
  wouldn't know to start them.
