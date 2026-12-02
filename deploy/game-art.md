# Game art: every picture slot

Put your own pictures in the games data folder, `data/games/art/` (on the
server: `<DATA_DIR>/games/art/`). Create the folder if it isn't there. No
restart is needed: a file with the right name shows up the next time
the page loads. When a slot has no file, Home Tools shows its own drawing.

Formats: `.webp`, `.jpg`, `.jpeg` or `.png`. If two files share a name,
the first one in that order wins. Names are lower case.

Game IDs: `minecraft`, `valheim`, `terraria`, `zomboid` (Project Zomboid),
`7dtd` (7 Days to Die), `enshrouded`.

## Per game
| Slot | File | Shape | Size to make | Where it shows |
|---|---|---|---|---|
| Cover | `<game>.jpg` | 3:4 portrait | 900 × 1200 (min 600 × 800) | Every server card of that game on the Servers page; also the catalog when there's no banner (center cropped to 3:2) |
| Banner | `<game>-banner.jpg` | 3:2 landscape | 1200 × 800 (min 750 × 500) | The game's card in **New server** (the catalog) |
| Icon | `<game>-icon.png` | 1:1 square | 256 × 256 | Server page header, the New server wizard header, "Also on ZimaOS". Shown at 44 px with rounded corners, so keep the subject in the middle 80% |
| ZimaOS app icon | `<game>-app.png` | 1:1 square | 512 × 512 PNG, transparent background OK | The app icon on the ZimaOS dashboard for servers **created after** the file is added |

## Per server (wins over the game's)
| Slot | File | Shape | Size to make |
|---|---|---|---|
| Cover | `<server id>.jpg` | 3:4 | 900 × 1200 |
| Icon | `<server id>-icon.png` | 1:1 | 256 × 256 |

The server ID is the name of its file in `data/games/servers/` (without `.json`).

## Notes
- **Covers** fill the card edge to edge (`object-fit: cover`). Keep text
  and faces out of the bottom ~15%, where the state chip and gradient sit,
  and out of the top-left corner, where the status chip is.
- Stopped servers show the cover faded to gray; that's on purpose.
- **ZimaOS app icon** needs `DOMAIN` set in the Home Tools app (it already
  is for HTTPS). ZimaOS loads the icon from
  `https://games.<DOMAIN>/api/games/<game>/art/app`, so it only works in a
  browser on your network. The icon is written into the app when the server
  is created: apps that already exist keep their old icon until you change
  it in ZimaOS (or remove and recreate the server). Without the file, new
  apps get the drawing from `deploy/icons/zimaos-<game>.png`.
- Keep covers under ~500 KB (WebP or JPG at quality 80) so the Servers page
  loads fast on phones.
