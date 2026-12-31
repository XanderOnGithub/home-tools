# Discord message design

## Before and after

| Surface | Previously | Now |
| --- | --- | --- |
| Status board | Embed with all names in one field | **Minecraft** · Running · started 2 hours ago. **2 of 20 online** stays visible. Expand **Playing now** for Steve and Alex. Each viewer controls their own view. |
| /sens | Inline fields repeated the game names and wrapped on phones | **Valorant sensitivity** · `0.236`. Below it, Overwatch 2 · 5 · 800 → 1600 DPI · 34.6 cm/360°. Choose source and target with game icons. Only Share posts the result. |
| /start, /stop, /restart | Progress and result used different strings and symbols | One card keeps the server and requester visible as “Restarting… Saving can take a minute.” becomes “Restarted.” Conflicts and failures replace progress too. |
| /whitelist | One unbounded comma-separated message | Private list with count, explicit empty state or complete text download above 20 players or 1,200 escaped characters. Public changes separate the restart instruction. |
| /blob | Text with an implicit attachment | Private gallery with alt text, native RGB picker, name, animation and randomization. Share posts a downloadable PNG or GIF. Non-ASCII names keep their display name and use a portable attachment filename. |
| Access | One long unverified message | Private request status with the owner’s approval path. A failed save no longer claims success. |

## Conventions and compatibility

Lead with the subject and outcome. Stack text vertically for narrow clients.
Use small secondary text for context and one separator before it. Green
means success, amber pending, gray neutral and red failure. The text also
names the state. Each target game has a distinct accent and native emoji. The chosen color
frames a blob. Keep disclosures for optional public information only.

1. Build plain replies in the command handlers and render them centrally
   in `cards.go`. Use the same layout for boards. Hash before adding the
   timestamp so unchanged boards stay quiet. Preserve the message ID on
   migration by clearing the old embed in the V2 edit.
2. Keep the verified-only controls as slash commands. Public power buttons
   or overflow actions would add another way to trigger disruptive changes.
   Open /sens or /blob with no arguments or prefill the original options.
   Both start privately. Edit the same card for 15 minutes. Share posts a
   separate result without controls. Cancel discards the draft. Session IDs
   rotate after updates so stale modals and double clicks cannot apply twice.
   The in-memory store validates the owner and holds at most 256 drafts.
   Claims cost O(1) on average. Insertions prune expired drafts in O(n).
   Restarting the bot clears drafts. The old /sens menu handler remains for
   public results from previous versions.
3. Keep dashboard-authored announcements as ordinary Discord messages for
   their exact formatting, link previews and explicit ping choice. Scheduled
   and manual polls retain native voting. Polls cannot share a V2 payload.
   Presence, persona rotation, autocomplete and settings keep their own APIs.

DiscordGo v0.29.0 provides containers, sections, thumbnails, galleries,
text displays, separators, files, rows, buttons, selects and classic modal
text inputs. The pinned version lacks typed collapsibles, overflow menus,
thumbnail sizing, labels, checkbox groups, checkboxes, radio groups,
modal uploads and color pickers. The adapter sends type 18 labels with type 4
text inputs and a type 28 color picker. DiscordGo may log an unknown type
18 when decoding a submit. The raw gateway handler reads these submissions
once independently of the typed handler. A picker submit refreshes the
preview. Dragging the picker sends no events to the bot. Profile colors
stay unchanged. No new dependency or persistent session state is needed.
Use the library's
rate-limited requests for V2 writes. Its webhook edit struct lacks flags
and its message decoder rejects type 24. Decode only the ID on board creation.
Rendering and hashing cost linear time in the displayed text.

## Community commands

- **/avatar** uses the selected member or the caller. Discord supplies the
  images. A server-specific avatar appears first when available, with links
  for both versions. The reply stays private.
- **/teams** uses Discord’s member picker for 2–20 players. A random split
  keeps the sizes within one player. Reshuffling keeps the roster. No rank
  data, voice tracking or game account linking is involved.
- **Apps → Quote** uses the selected message and author. A private preview
  shows the text and source link. Share posts the snapshot in the same
  channel. It does not follow edits or deletions. Spoilers, webhook posts,
  empty text and oversized quotes are rejected.

These three actions bypass household command history. Team and quote drafts
use the same bounded, in-memory preview store. No server browser is exposed.

## Public service status

Use `/status` for a private overview or `/status game:valorant` to open
one service. Select a row from the menu to see details and a related link.
Switch regions, refresh, or share the exact snapshot in the original
channel. No household games, addresses or usage records are involved.
The bot's rotating presence remains a separate setting.

| Entry | Scope and evidence |
| --- | --- |
| Epic Games | Public incident, component and maintenance summary |
| Riot Client | Global Riot Client notices |
| League of Legends, VALORANT | Publisher notices for NA1/NA or EUW1/EU |
| Microsoft / Xbox, PlayStation | US by default, UK for Europe West. Microsoft coverage is Xbox only |
| Nintendo | US network and maintenance notices |
| Escape from Tarkov | Publisher component flags including matchmaking |
| Steam | Connection directory response only |
| CS2, Path of Exile 2, Overwatch | Concurrent Steam players only, excludes other launchers |
| Deadlock | Recent matches in the community Deadlock API |
| Minecraft | A fixed Java profile lookup, no Realms or Bedrock coverage |
| Blizzard / Battle.net | Public sign-in configuration only. No authentication attempt |

A green result means the source lists no active issue. Amber indicates a
notice, which may affect only some players. Blue diamonds mark limited
signals that cannot establish game health. Unknown means no usable data.
The source URLs are fixed in `service_feeds.go`. These public feeds need
no keys and may change. Check them from a development shell with

```sh
CHECK_GAME_FEEDS=1 go test -count=1 -run TestLiveServiceFeeds -v ./tools/discord
```

The first overview checks feeds concurrently. Each unique region and
service shares a 60-second cache, including failures. Each response has
a six-second deadline and a 2 MiB limit. The bot never follows redirects.
Only active notices offer **DM when clear**. A watch runs for up to six
hours, survives closing the preview and ends on restart. Reopen the same
service and region to stop it. The bot checks watched feeds once a minute,
sends one best-effort DM after a clear report and never alerts on missing
data or player counts. DMs may be blocked by the recipient's settings.

## Live checks

Use a separate test bot, test data and a private guild. Avoid production
servers for power tests.

- In a test guild, check /status in both regions, open a game, share a snapshot and test opt-in DM delivery.
- Check both avatar links, an odd-sized team shuffle, a shared quote and
  the original message link. Confirm that no team selection sends a ping
  and an unverified account gets no server suggestions.
- On desktop and phone, migrate an embed board. Check the same message link,
  disclosure, empty server, offline state and an unchanged tick. Delete the
  message and change status to check recreation. See [rollback](../../deploy/README.md#manual-update-without-github-actions).
- Try a conversion from a DM and a guild, then select as the original user,
  another member and after 15 minutes. Only Share should post publicly. Test Swap games and invalid DPI.
- Open /blob, pick black, change the name, animate and randomize. Verify
  the previous file disappears with each update and Cancel posts nothing.
  Reopen and share once. Confirm the public result has no buttons.
- Verify a rejected command, an approved restart, two simultaneous retries
  and an unavailable games API. Check that no unrequested mention fires.
- Check private whitelist downloads, Valheim restart guidance, static and
  animated blob downloads, a dashboard post and a native poll.
- If publishing manually, check the image tag, running health commit and
  bot reconnect before moving another installation.

[Components](https://docs.discord.com/developers/components/reference) ·
[Message edits](https://docs.discord.com/developers/resources/message#edit-message) ·
[Change log](https://docs.discord.com/developers/change-log) ·
[DiscordGo v0.29.0](https://github.com/bwmarrin/discordgo/tree/v0.29.0)
