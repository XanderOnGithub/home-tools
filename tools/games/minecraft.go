package games

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/XanderOnGithub/home-tools/internal/httpx"
)

// Minecraft control (decision #69): who's an operator, whitelisted or
// banned, quick world settings, and actions on players. Reading comes
// from the server's own files (ops.json, whitelist.json,
// banned-players.json, server.properties) when its folder is mounted into
// Home Tools (decision #68), else from RCON where it can say. Every change
// goes through RCON, exactly like typing the command in the console: Home
// Tools never writes the game's files here, and nothing restarts.

// mcPlayer is one entry of Minecraft's own lists.
type mcPlayer struct {
	Name    string `json:"name"`
	UUID    string `json:"uuid,omitempty"`
	Level   int    `json:"level,omitempty"`   // operators: 1–4
	Reason  string `json:"reason,omitempty"`  // bans
	By      string `json:"by,omitempty"`      // bans: who banned them ("Server", a player)
	Since   string `json:"since,omitempty"`   // bans: as Minecraft wrote it, "2026-11-29 18:00:00 -0500"
	Expires string `json:"expires,omitempty"` // bans: "forever" or a time
}

type mcWhitelist struct {
	Enabled *bool      `json:"enabled"` // nil = unknown (no files)
	Players []mcPlayer `json:"players"`
}

// mcRule is a game rule the page shows as a switch (bool) or a number.
type mcRule struct {
	Key   string `json:"key"` // the name this server answered to
	Label string `json:"label"`
	Kind  string `json:"kind"` // "bool" | "int"
	Value string `json:"value"`
}

type mcWorld struct {
	Difficulty string   `json:"difficulty,omitempty"` // peaceful | easy | normal | hard
	Time       int      `json:"time"`                 // ticks into the day, 0–23999; -1 = unknown
	Rules      []mcRule `json:"rules"`
}

// mcOverview is GET /api/servers/{id}/minecraft. A nil list means
// "unknown" (sent as null), an empty one "nobody".
type mcOverview struct {
	Files     bool         `json:"files"`                // the server's folder is readable here
	FilesHint string       `json:"files_hint,omitempty"` // how to connect it when it isn't
	Live      bool         `json:"live"`                 // RCON answered: changes work
	Whitelist *mcWhitelist `json:"whitelist,omitempty"`
	Ops       []mcPlayer   `json:"ops"`
	Bans      []mcPlayer   `json:"bans"`
	World     *mcWorld     `json:"world,omitempty"` // only while live
}

// mcFiles returns the server's folder and whether it's readable; when it
// isn't, hint says what to set up.
func mcFiles(srv Server) (dir, hint string) {
	dir = srv.Files
	if dir == "" && srv.Managed != nil {
		dir = filepath.Join(srv.Managed.Storage, "data") // the adapter mounts <storage>/data at /data
	}
	if dir == "" {
		return "", "Set files in this server's file to its folder (the one with server.properties), mounted into Home Tools, to see operators and bans."
	}
	if _, err := os.Stat(filepath.Join(dir, "server.properties")); err != nil {
		return "", "Home Tools can't see " + dir + ". Add that folder to the Home Tools app (same path inside, read-only is enough) to see operators and bans."
	}
	return dir, ""
}

const maxListFile = 4 << 20 // a few thousand entries; anything bigger isn't Minecraft's

// readMCList reads one of Minecraft's player lists. A missing file is an
// empty list (Minecraft creates them on first use).
func readMCList(dir, file string) ([]mcPlayer, error) {
	f, err := os.Open(filepath.Join(dir, file))
	if errors.Is(err, fs.ErrNotExist) {
		return []mcPlayer{}, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, maxListFile))
	if err != nil {
		return nil, err
	}
	var entries []struct {
		UUID    string `json:"uuid"`
		Name    string `json:"name"`
		Level   int    `json:"level"`
		Reason  string `json:"reason"`
		Source  string `json:"source"`
		Created string `json:"created"`
		Expires string `json:"expires"`
	}
	if len(strings.TrimSpace(string(raw))) == 0 {
		return []mcPlayer{}, nil // Minecraft can leave an empty file behind
	}
	if err := json.Unmarshal(raw, &entries); err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	out := make([]mcPlayer, 0, len(entries))
	for _, e := range entries {
		if e.Name == "" {
			continue
		}
		out = append(out, mcPlayer{Name: e.Name, UUID: e.UUID, Level: e.Level, Reason: e.Reason,
			By: e.Source, Since: e.Created, Expires: e.Expires})
	}
	slices.SortFunc(out, func(a, b mcPlayer) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	return out, nil
}

// readProperties reads server.properties as key → value. Only plain
// values are needed here (true/false, words), so escapes stay as written.
func readProperties(dir string) (map[string]string, error) {
	f, err := os.Open(filepath.Join(dir, "server.properties"))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	props := map[string]string{}
	sc := bufio.NewScanner(io.LimitReader(f, 1<<20))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || line[0] == '#' || line[0] == '!' {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		props[strings.TrimSpace(k)] = strings.TrimSpace(v)
	}
	return props, sc.Err()
}

// ruleDef is a game rule the page offers. Names are tried in order: newer
// versions renamed some rules (snake_case, 1.21.11), and a server only
// answers to its own name. Rules no name works for are left out.
type ruleDef struct {
	Names []string
	Label string
	Kind  string
}

var mcRules = []ruleDef{
	{[]string{"keepInventory", "keep_inventory"}, "Keep items when you die", "bool"},
	{[]string{"doImmediateRespawn", "immediate_respawn"}, "Respawn right away", "bool"},
	{[]string{"pvp"}, "Players can hurt each other", "bool"},
	{[]string{"mobGriefing", "mob_griefing"}, "Mobs break blocks", "bool"},
	{[]string{"doFireTick", "fire_spread", "do_fire_tick"}, "Fire spreads", "bool"},
	{[]string{"doInsomnia", "spawn_phantoms", "do_insomnia"}, "Phantoms come at night", "bool"},
	{[]string{"doDaylightCycle", "advance_time", "do_daylight_cycle"}, "Day and night go by", "bool"},
	{[]string{"doWeatherCycle", "advance_weather", "do_weather_cycle"}, "Weather changes", "bool"},
	{[]string{"playersSleepingPercentage", "players_sleeping_percentage"}, "Sleeping players needed to skip the night (%)", "int"},
}

// ruleOf finds the rule with name among every rule's names.
func ruleOf(name string) (ruleDef, bool) {
	for _, r := range mcRules {
		if slices.Contains(r.Names, name) {
			return r, true
		}
	}
	return ruleDef{}, false
}

var (
	ruleAnswer       = regexp.MustCompile(`(?i)currently set to:?\s*(-?\w+)`)
	difficultyAnswer = regexp.MustCompile(`(?i)difficulty is (\w+)`)
	timeAnswer       = regexp.MustCompile(`(?i)time is (\d+)`)
)

// liveWorld reads the world settings over one RCON login, plus the
// whitelist when there are no files to read it from.
func liveWorld(ctx context.Context, srv Server, wantWhitelist bool) (*mcWorld, []string, error) {
	world := &mcWorld{Time: -1, Rules: []mcRule{}}
	var whitelisted []string
	err := rconSession(ctx, srv.Query, srv.RCONPassword, func(run func(string) (string, error)) error {
		if wantWhitelist {
			out, err := run("whitelist list")
			if err != nil {
				return err
			}
			if whitelisted, err = parseWhitelist(out); err != nil {
				whitelisted = nil
			}
		}
		out, err := run("difficulty")
		if err != nil {
			return err
		}
		if m := difficultyAnswer.FindStringSubmatch(clean(out)); m != nil {
			world.Difficulty = strings.ToLower(m[1])
		}
		if out, err = run("time query daytime"); err != nil {
			return err
		}
		if m := timeAnswer.FindStringSubmatch(clean(out)); m != nil {
			world.Time, _ = strconv.Atoi(m[1])
		}
		for _, r := range mcRules {
			for _, name := range r.Names {
				out, err := run("gamerule " + name)
				if err != nil {
					return err
				}
				if m := ruleAnswer.FindStringSubmatch(clean(out)); m != nil {
					world.Rules = append(world.Rules, mcRule{Key: name, Label: r.Label, Kind: r.Kind, Value: strings.ToLower(m[1])})
					break
				}
			}
		}
		return nil
	})
	return world, whitelisted, err
}

// clean removes Minecraft's § color codes.
func clean(s string) string { return colorCode.ReplaceAllString(s, "") }

// getMinecraft answers the overview. Files and RCON each fill what they
// can; neither failing is an error, the page says what's missing.
func (h *handlers) getMinecraft(w http.ResponseWriter, r *http.Request) {
	srv, ok := h.server(w, r)
	if !ok {
		return
	}
	if srv.Game != GameMinecraft {
		httpx.WriteError(w, http.StatusNotFound, "only Minecraft servers have this page")
		return
	}
	var ov mcOverview
	dir, hint := mcFiles(srv)
	ov.Files, ov.FilesHint = dir != "", hint
	if dir != "" {
		ov.Whitelist = &mcWhitelist{Players: []mcPlayer{}}
		var err error
		if ov.Whitelist.Players, err = readMCList(dir, "whitelist.json"); err != nil {
			h.log.Warn("minecraft files", "server", srv.ID, "err", err)
		}
		if ov.Ops, err = readMCList(dir, "ops.json"); err != nil {
			h.log.Warn("minecraft files", "server", srv.ID, "err", err)
		}
		if ov.Bans, err = readMCList(dir, "banned-players.json"); err != nil {
			h.log.Warn("minecraft files", "server", srv.ID, "err", err)
		}
		if props, err := readProperties(dir); err == nil {
			if v, ok := props["white-list"]; ok {
				on := v == "true"
				ov.Whitelist.Enabled = &on
			}
		}
		for _, list := range [][]mcPlayer{ov.Whitelist.Players, ov.Ops, ov.Bans} {
			for _, p := range list {
				if p.UUID != "" {
					h.heads.remember(p.Name, p.UUID) // faces for people who aren't online
				}
			}
		}
	}
	if srv.Query != "" {
		ctx, cancel := context.WithTimeout(r.Context(), commandTimeout)
		defer cancel()
		world, names, err := liveWorld(ctx, srv, dir == "")
		if err != nil {
			h.log.Debug("minecraft live", "server", srv.ID, "err", err) // stopped: normal
		} else {
			ov.Live, ov.World = true, world
			if dir == "" && names != nil {
				ov.Whitelist = &mcWhitelist{Players: make([]mcPlayer, len(names))}
				for i, n := range names {
					ov.Whitelist.Players[i] = mcPlayer{Name: n}
				}
			}
		}
	}
	httpx.WriteJSON(w, http.StatusOK, ov)
}

// playerActions are what the page can do to one player, as RCON commands.
var playerActions = map[string]string{
	"op": "op", "deop": "deop", "whitelist": "whitelist add", "unwhitelist": "whitelist remove",
	"ban": "ban", "pardon": "pardon", "kick": "kick", "gamemode": "gamemode",
}

var gameModes = []string{"survival", "creative", "adventure", "spectator"}

// checkReason allows a short, single-line reason (kick and ban messages).
func checkReason(s string) (string, error) {
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) > 100 {
		return "", errors.New("reason is too long (100 characters at most)")
	}
	if strings.IndexFunc(s, unicode.IsControl) >= 0 {
		return "", errors.New("reason must be one line")
	}
	return s, nil
}

// postPlayer runs one action on a player: POST {"action": "ban",
// "reason": "griefing"} or {"action": "gamemode", "mode": "creative"}.
func (h *handlers) postPlayer(w http.ResponseWriter, r *http.Request) {
	srv, ok := h.rconServer(w, r)
	if !ok {
		return
	}
	var body struct {
		Action string `json:"action"`
		Reason string `json:"reason"`
		Mode   string `json:"mode"`
	}
	if err := httpx.DecodeJSON(w, r, &body); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	player := r.PathValue("player")
	cmd, ok := playerActions[body.Action]
	switch {
	case !playerName.MatchString(player):
		httpx.WriteError(w, http.StatusBadRequest, "not a Minecraft username: 3–16 letters, digits or _")
		return
	case !ok:
		httpx.WriteError(w, http.StatusBadRequest, "unknown action "+strconv.Quote(body.Action))
		return
	}
	reason, err := checkReason(body.Reason)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	switch body.Action {
	case "gamemode":
		if !slices.Contains(gameModes, body.Mode) {
			httpx.WriteError(w, http.StatusBadRequest, "mode must be survival, creative, adventure or spectator")
			return
		}
		cmd += " " + body.Mode + " " + player
	case "ban", "kick":
		cmd += " " + player
		if reason != "" {
			cmd += " " + reason
		}
	default:
		cmd += " " + player
	}
	h.run(w, r, srv, cmd)
}

// postWorld changes one world setting: exactly one of whitelist (on/off),
// difficulty, time, weather, rule, or save.
func (h *handlers) postWorld(w http.ResponseWriter, r *http.Request) {
	srv, ok := h.rconServer(w, r)
	if !ok {
		return
	}
	var body struct {
		Whitelist  *bool   `json:"whitelist"`
		Difficulty *string `json:"difficulty"`
		Time       *string `json:"time"`
		Weather    *string `json:"weather"`
		Rule       *struct {
			Key   string `json:"key"`
			Value string `json:"value"`
		} `json:"rule"`
		Save bool `json:"save"`
	}
	if err := httpx.DecodeJSON(w, r, &body); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	n := 0
	for _, set := range []bool{body.Whitelist != nil, body.Difficulty != nil, body.Time != nil, body.Weather != nil, body.Rule != nil, body.Save} {
		if set {
			n++
		}
	}
	if n != 1 {
		httpx.WriteError(w, http.StatusBadRequest, "change one thing per request")
		return
	}
	bad := func(msg string) { httpx.WriteError(w, http.StatusBadRequest, msg) }
	var cmd string
	switch {
	case body.Whitelist != nil:
		cmd = "whitelist " + map[bool]string{true: "on", false: "off"}[*body.Whitelist]
	case body.Difficulty != nil:
		if !slices.Contains([]string{"peaceful", "easy", "normal", "hard"}, *body.Difficulty) {
			bad("difficulty must be peaceful, easy, normal or hard")
			return
		}
		cmd = "difficulty " + *body.Difficulty
	case body.Time != nil:
		if !slices.Contains([]string{"day", "noon", "night", "midnight"}, *body.Time) {
			bad("time must be day, noon, night or midnight")
			return
		}
		cmd = "time set " + *body.Time
	case body.Weather != nil:
		if !slices.Contains([]string{"clear", "rain", "thunder"}, *body.Weather) {
			bad("weather must be clear, rain or thunder")
			return
		}
		cmd = "weather " + *body.Weather
	case body.Rule != nil:
		rule, ok := ruleOf(body.Rule.Key)
		if !ok {
			bad("not a rule this page changes: " + strconv.Quote(body.Rule.Key))
			return
		}
		v := body.Rule.Value
		if rule.Kind == "bool" && v != "true" && v != "false" {
			bad(rule.Label + ": true or false")
			return
		}
		if n, err := strconv.Atoi(v); rule.Kind == "int" && (err != nil || n < 0 || n > 100) {
			bad(rule.Label + ": a number from 0 to 100")
			return
		}
		cmd = "gamerule " + body.Rule.Key + " " + v
	case body.Save:
		cmd = "save-all"
	}
	h.run(w, r, srv, cmd)
}

// putName renames a server in Home Tools only ({"name": "Summer SMP"}):
// the container, ZimaOS app and game keep theirs.
func (h *handlers) putName(w http.ResponseWriter, r *http.Request) {
	srv, ok := h.server(w, r)
	if !ok {
		return
	}
	var body struct {
		Name string `json:"name"`
	}
	if err := httpx.DecodeJSON(w, r, &body); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	name := strings.Join(strings.Fields(body.Name), " ")
	if n := utf8.RuneCountInString(name); n == 0 || n > 40 {
		httpx.WriteError(w, http.StatusBadRequest, "a name of 1–40 characters")
		return
	}
	old := srv.Name
	srv.Name = name
	if err := h.store.SaveServer(srv); err != nil {
		httpx.ServerError(w, r, h.log, err)
		return
	}
	h.audit().Record("rename", srv.ID, true, old+" → "+name)
	h.snap.reset()
	httpx.WriteJSON(w, http.StatusOK, h.viewOf(srv))
}
