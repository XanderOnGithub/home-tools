package chat

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const logLines = 40 // log lines the model sees: errors are near the end

// problem matches log lines worth a look: Minecraft's [WARN]/[ERROR],
// Java's exceptions, Valheim/Unity's warnings and errors.
var problem = regexp.MustCompile(`(?i)\b(warn(ing)?|error|severe|fatal|exception|failed|crash)`)

func serverPath(s gameServer, rest string) string {
	return "/api/servers/" + url.PathEscape(s.ID) + rest
}

func gameServerInfoTool() Tool {
	return Tool{
		Name:        "game_server_info",
		Description: "Details about one game server. about: players = whitelist, operators, admins, bans; logs = recent log lines; warnings = only warnings and errors; activity = who played, who was on last, who played most and for how long, joins and leaves; history = changes made through Home Tools; settings = Minecraft settings; addons = plugins and mods.",
		Params: schema(map[string]any{
			"server": str("The server's name, or its game (\"minecraft\") if there's one of that game"),
			"about":  enum("What to look at", "players", "logs", "warnings", "activity", "history", "settings", "addons"),
			"days":   num("For activity: how many days back (1 to 90, default 30)"),
		}, "server", "about"),
		Label: "Looking at the server",
		Read: func(ctx context.Context, env Env, args json.RawMessage) (string, error) {
			var a struct {
				Server, About string
				Days          float64
			}
			if err := decode(args, &a); err != nil {
				return "", err
			}
			s, err := findServer(ctx, env, a.Server)
			if err != nil {
				return "", err
			}
			switch a.About {
			case "players":
				return serverPeople(ctx, env, s)
			case "logs", "warnings":
				lines, err := env.API.Lines(ctx, "games", serverPath(s, "/logs"), 2*time.Second)
				if err != nil {
					return "", err
				}
				what := "log lines"
				if a.About == "warnings" {
					lines, what = slices.DeleteFunc(lines, func(l string) bool { return !problem.MatchString(l) }), "warnings and errors"
				}
				if len(lines) == 0 {
					if a.About == "warnings" {
						return "No warnings or errors in the last 200 lines of " + s.Name + "'s log.", nil
					}
					return s.Name + "'s log is empty.", nil
				}
				lines = lines[max(0, len(lines)-logLines):]
				for i, l := range lines {
					lines[i] = clip(l, 240)
				}
				return untrusted(fmt.Sprintf("last %d %s of %s", len(lines), what, s.Name), strings.Join(lines, "\n")), nil
			case "activity":
				if s.Game == "minecraft" {
					if text, ok := playtime(ctx, env, s, a.Days); ok {
						return text, nil
					}
				}
				if len(s.Activity) == 0 {
					return "No joins or leaves on " + s.Name + " since it last started (Home Tools only sees this run's log).", nil
				}
				var b strings.Builder
				// Who was on last: each player's newest event.
				seen := map[string]bool{}
				var last []string
				for _, e := range s.Activity {
					if seen[e.Player] {
						continue
					}
					seen[e.Player] = true
					when := "online now"
					if e.Kind == "leave" {
						when = "left " + e.At.In(env.Now.Location()).Format("Mon 15:04")
					}
					last = append(last, e.Player+" ("+when+")")
				}
				b.WriteString("Last seen: " + strings.Join(last[:min(len(last), 8)], ", ") + "\n")
				for _, e := range s.Activity[:min(len(s.Activity), 15)] {
					verb := "joined"
					if e.Kind == "leave" {
						verb = "left"
					}
					fmt.Fprintf(&b, "%s: %s %s\n", e.At.In(env.Now.Location()).Format("Mon 15:04"), e.Player, verb)
				}
				return untrusted("joins and leaves on "+s.Name+", newest first", b.String()), nil
			case "history":
				var entries []struct {
					At     time.Time `json:"at"`
					Action string    `json:"action"`
					OK     bool      `json:"ok"`
					Detail string    `json:"detail"`
				}
				if err := env.API.Call(ctx, "games", http.MethodGet, serverPath(s, "/audit"), nil, &entries); err != nil {
					return "", err
				}
				if len(entries) == 0 {
					return "Nothing done to " + s.Name + " through Home Tools yet.", nil
				}
				var b strings.Builder
				for _, e := range entries[:min(len(entries), 12)] {
					ok := ""
					if !e.OK {
						ok = " (failed)"
					}
					fmt.Fprintf(&b, "%s: %s%s %s\n", e.At.In(env.Now.Location()).Format("Jan 2 15:04"), e.Action, ok, clip(e.Detail, 120))
				}
				return untrusted("changes to "+s.Name+", newest first", b.String()), nil
			case "settings":
				if s.Game != "minecraft" {
					return "Only Minecraft settings can be read here; " + s.Name + " is " + s.Game + ".", nil
				}
				props, err := properties(ctx, env, s)
				if err != nil {
					return "", err
				}
				var b strings.Builder
				for _, p := range props.Fields {
					fmt.Fprintf(&b, "%s (%s) = %s\n", p.Key, p.Label, p.Value)
				}
				return untrusted(s.Name+"'s server.properties", b.String()), nil
			case "addons":
				if s.Game != "minecraft" {
					return "Only Minecraft plugins, mods and datapacks can be listed here.", nil
				}
				var v struct {
					Platform struct {
						Software string `json:"software"`
						Version  string `json:"version"`
					} `json:"platform"`
					Items []struct {
						File    string `json:"file"`
						Kind    string `json:"kind"`
						Project *struct {
							Title string `json:"title"`
						} `json:"project"`
						Update *struct {
							Version string `json:"version"`
						} `json:"update"`
					} `json:"items"`
				}
				if err := env.API.Call(ctx, "games", http.MethodGet, serverPath(s, "/content"), nil, &v); err != nil {
					return "", err
				}
				var b strings.Builder
				fmt.Fprintf(&b, "%s runs %s %s.\n", s.Name, v.Platform.Software, v.Platform.Version)
				for _, it := range v.Items {
					name := it.File
					if it.Project != nil {
						name = it.Project.Title
					}
					fmt.Fprintf(&b, "- %s (%s)", name, it.Kind)
					if it.Update != nil {
						fmt.Fprintf(&b, ", update to %s available", it.Update.Version)
					}
					b.WriteString("\n")
				}
				if len(v.Items) == 0 {
					b.WriteString("No plugins, mods or datapacks.\n")
				}
				return untrusted("add-ons", b.String()), nil
			}
			return "", fmt.Errorf("about must be players, logs, activity, history, settings or addons")
		},
	}
}

// serverPeople lists who may do what on a server.
func serverPeople(ctx context.Context, env Env, s gameServer) (string, error) {
	var b strings.Builder
	if p := s.Players; p != nil && s.running() {
		fmt.Fprintf(&b, "Online now (%d of %d): %s\n", p.Online, p.Max, list(p.Names))
	}
	names := func(ps []struct {
		Name   string `json:"name"`
		Reason string `json:"reason"`
	}) string {
		out := make([]string, len(ps))
		for i, p := range ps {
			out[i] = p.Name
			if p.Reason != "" {
				out[i] += " (" + p.Reason + ")"
			}
		}
		return list(out)
	}
	type person = struct {
		Name   string `json:"name"`
		Reason string `json:"reason"`
	}
	switch s.Game {
	case "minecraft":
		var v struct {
			FilesHint string `json:"files_hint"`
			Whitelist *struct {
				Enabled *bool    `json:"enabled"`
				Players []person `json:"players"`
			} `json:"whitelist"`
			Ops  []person `json:"ops"`
			Bans []person `json:"bans"`
		}
		if err := env.API.Call(ctx, "games", http.MethodGet, serverPath(s, "/minecraft"), nil, &v); err != nil {
			return "", err
		}
		if w := v.Whitelist; w != nil {
			state := ""
			if w.Enabled != nil {
				state = map[bool]string{true: " (on)", false: " (off)"}[*w.Enabled]
			}
			fmt.Fprintf(&b, "Whitelist%s: %s\n", state, names(w.Players))
		}
		if v.Ops != nil {
			fmt.Fprintf(&b, "Operators: %s\n", names(v.Ops))
		}
		if v.Bans != nil {
			fmt.Fprintf(&b, "Banned: %s\n", names(v.Bans))
		}
		if v.Whitelist == nil && v.Ops == nil && v.FilesHint != "" {
			b.WriteString("Lists unknown: " + v.FilesHint + "\n")
		}
	case "valheim":
		var v struct {
			FilesHint string `json:"files_hint"`
			Lists     map[string][]struct {
				ID   string `json:"id"`
				Name string `json:"name"`
			} `json:"lists"`
		}
		if err := env.API.Call(ctx, "games", http.MethodGet, serverPath(s, "/valheim"), nil, &v); err != nil {
			return "", err
		}
		for _, key := range []string{"admins", "permitted", "banned"} {
			var out []string
			for _, p := range v.Lists[key] {
				out = append(out, cmp(p.Name, p.ID))
			}
			fmt.Fprintf(&b, "%s: %s\n", map[string]string{"admins": "Admins", "permitted": "Whitelist (permitted)", "banned": "Banned"}[key], list(out))
		}
		if v.Lists == nil && v.FilesHint != "" {
			b.WriteString("Lists unknown: " + v.FilesHint + "\n")
		}
	default:
		if b.Len() == 0 {
			return "Home Tools has no player lists for " + s.Game + ".", nil
		}
	}
	return untrusted("people on "+s.Name, b.String()), nil
}

func renameServer(ctx context.Context, env Env, ref, name string) (*Action, error) {
	name = strings.Join(strings.Fields(name), " ")
	if name == "" || utf8.RuneCountInString(name) > 40 {
		return nil, fmt.Errorf("give new_name: 1 to 40 characters")
	}
	s, err := findServer(ctx, env, ref)
	if err != nil {
		return nil, err
	}
	return &Action{
		Title:   "Rename " + s.Name,
		Verb:    "Renaming",
		Details: []Detail{{"Now", s.Name}, {"New name", name}, {"Changes", "Only the name in Home Tools, not the ZimaOS app"}},
		Run: func(ctx context.Context) (string, error) {
			if err := env.API.Call(ctx, "games", http.MethodPut, serverPath(s, "/name"), map[string]string{"name": name}, nil); err != nil {
				return "", err
			}
			return "Renamed to " + name + ".", nil
		},
	}, nil
}

// rconServer finds a Minecraft server that takes commands right now.
func rconServer(ctx context.Context, env Env, ref string) (gameServer, error) {
	s, err := findServer(ctx, env, ref)
	switch {
	case err != nil:
		return s, err
	case s.Game != "minecraft":
		return s, fmt.Errorf("%s is %s, not Minecraft", s.Name, s.Game)
	case !s.running():
		return s, fmt.Errorf("%s isn't running, so it can't take commands", s.Name)
	case !s.Console:
		return s, fmt.Errorf("%s has no RCON set up, so Home Tools can't send it commands", s.Name)
	}
	return s, nil
}

func minecraftPlayerTool() Tool {
	// the chat's words → the games API's actions
	actions := map[string][2]string{
		"whitelist_add": {"whitelist", "Add %s to the whitelist"}, "whitelist_remove": {"unwhitelist", "Remove %s from the whitelist"},
		"op": {"op", "Make %s an operator"}, "deop": {"deop", "Take operator from %s"},
		"kick": {"kick", "Kick %s"}, "ban": {"ban", "Ban %s"}, "unban": {"pardon", "Unban %s"},
		"gamemode": {"gamemode", "Set %s's game mode"},
	}
	return Tool{
		Name:        "minecraft_player",
		Description: "Do something to a Minecraft player: whitelist add or remove, op, deop, kick, ban, unban or set game mode. The person confirms first.",
		Params: schema(map[string]any{
			"server": str("The server's name"),
			"player": str("Minecraft username"),
			"action": enum("What to do", "whitelist_add", "whitelist_remove", "op", "deop", "kick", "ban", "unban", "gamemode"),
			"mode":   enum("Only for gamemode", "survival", "creative", "adventure", "spectator"),
			"reason": str("Optional, for kick or ban"),
		}, "server", "player", "action"),
		Label: "Getting that ready",
		Plan: func(ctx context.Context, env Env, args json.RawMessage) (*Action, error) {
			var a struct{ Server, Player, Action, Mode, Reason string }
			if err := decode(args, &a); err != nil {
				return nil, err
			}
			act, ok := actions[a.Action]
			switch {
			case !ok:
				return nil, fmt.Errorf("unknown action %q", a.Action)
			case !mcName.MatchString(a.Player):
				return nil, fmt.Errorf("%q isn't a Minecraft username (3–16 letters, digits or _)", a.Player)
			case a.Action == "gamemode" && !slices.Contains([]string{"survival", "creative", "adventure", "spectator"}, a.Mode):
				return nil, fmt.Errorf("gamemode needs mode: survival, creative, adventure or spectator")
			case utf8.RuneCountInString(a.Reason) > 100 || strings.ContainsAny(a.Reason, "\r\n"):
				return nil, fmt.Errorf("reason must be one line of at most 100 characters")
			}
			s, err := rconServer(ctx, env, a.Server)
			if err != nil {
				return nil, err
			}
			body := map[string]string{"action": act[0]}
			details := []Detail{{"Server", s.Name}, {"Player", a.Player}}
			if a.Action == "gamemode" {
				body["mode"] = a.Mode
				details = append(details, Detail{"Game mode", a.Mode})
			}
			if (a.Action == "kick" || a.Action == "ban") && strings.TrimSpace(a.Reason) != "" {
				body["reason"] = strings.TrimSpace(a.Reason)
				details = append(details, Detail{"Reason", body["reason"]})
			}
			return &Action{
				Title:   fmt.Sprintf(act[1], a.Player),
				Verb:    "Sending",
				Details: details,
				Run: func(ctx context.Context) (string, error) {
					var out struct {
						Output string `json:"output"`
					}
					if err := env.API.Call(ctx, "games", http.MethodPost, serverPath(s, "/players/"+url.PathEscape(a.Player)), body, &out); err != nil {
						return "", err
					}
					return cmp(strings.TrimSpace(out.Output), "Done."), nil
				},
			}, nil
		},
	}
}

func minecraftWorldTool() Tool {
	return Tool{
		Name:        "minecraft_world",
		Description: "Change a Minecraft world: whitelist on or off, difficulty, time, weather, or save it now. The person confirms first.",
		Params: schema(map[string]any{
			"server": str("The server's name"),
			"change": enum("What to change", "whitelist", "difficulty", "time", "weather", "save"),
			"value":  str("whitelist: on or off; difficulty: peaceful, easy, normal or hard; time: day, noon, night or midnight; weather: clear, rain or thunder; save: leave out"),
		}, "server", "change"),
		Label: "Getting that ready",
		Plan: func(ctx context.Context, env Env, args json.RawMessage) (*Action, error) {
			var a struct{ Server, Change, Value string }
			if err := decode(args, &a); err != nil {
				return nil, err
			}
			allowed := map[string][]string{
				"whitelist": {"on", "off"}, "difficulty": {"peaceful", "easy", "normal", "hard"},
				"time": {"day", "noon", "night", "midnight"}, "weather": {"clear", "rain", "thunder"},
			}
			v := strings.ToLower(strings.TrimSpace(a.Value))
			body := map[string]any{}
			title := ""
			switch a.Change {
			case "save":
				body["save"], title = true, "Save the world"
			case "whitelist", "difficulty", "time", "weather":
				if !slices.Contains(allowed[a.Change], v) {
					return nil, fmt.Errorf("%s must be %s", a.Change, list(allowed[a.Change]))
				}
				if a.Change == "whitelist" {
					body["whitelist"] = v == "on"
					title = "Turn the whitelist " + v
				} else {
					body[a.Change] = v
					title = "Set " + a.Change + " to " + v
				}
			default:
				return nil, fmt.Errorf("change must be whitelist, difficulty, time, weather or save")
			}
			s, err := rconServer(ctx, env, a.Server)
			if err != nil {
				return nil, err
			}
			return &Action{
				Title:   title,
				Verb:    "Sending",
				Details: []Detail{{"Server", s.Name}},
				Run: func(ctx context.Context) (string, error) {
					var out struct {
						Output string `json:"output"`
					}
					if err := env.API.Call(ctx, "games", http.MethodPost, serverPath(s, "/minecraft"), body, &out); err != nil {
						return "", err
					}
					return cmp(strings.TrimSpace(out.Output), "Done."), nil
				},
			}, nil
		},
	}
}

type propsView struct {
	Fields []struct {
		Key     string   `json:"key"`
		Label   string   `json:"label"`
		Kind    string   `json:"kind"`
		Options []string `json:"options"`
		Value   string   `json:"value"`
		Locked  bool     `json:"locked"`
	} `json:"fields"`
	Writable bool   `json:"writable"`
	Hint     string `json:"writable_hint"`
}

func properties(ctx context.Context, env Env, s gameServer) (propsView, error) {
	var v propsView
	return v, env.API.Call(ctx, "games", http.MethodGet, serverPath(s, "/properties"), nil, &v)
}

func minecraftSettingTool() Tool {
	return Tool{
		Name:        "minecraft_setting",
		Description: "Change one line of a Minecraft server's server.properties, like view-distance or max-players. Takes effect after a restart. The person confirms first.",
		Params: schema(map[string]any{
			"server": str("The server's name"),
			"key":    str("The setting's key, like view-distance"),
			"value":  str("The new value"),
		}, "server", "key", "value"),
		Label: "Getting that ready",
		Plan: func(ctx context.Context, env Env, args json.RawMessage) (*Action, error) {
			var a struct{ Server, Key, Value string }
			if err := decode(args, &a); err != nil {
				return nil, err
			}
			s, err := findServer(ctx, env, a.Server)
			if err != nil {
				return nil, err
			}
			if s.Game != "minecraft" {
				return nil, fmt.Errorf("%s isn't a Minecraft server", s.Name)
			}
			props, err := properties(ctx, env, s)
			if err != nil {
				return nil, err
			}
			if !props.Writable {
				return nil, fmt.Errorf("Home Tools can't change %s's files: %s", s.Name, props.Hint)
			}
			key, value := strings.TrimSpace(a.Key), strings.TrimSpace(a.Value)
			var keys []string
			for _, f := range props.Fields {
				if f.Locked {
					continue
				}
				keys = append(keys, f.Key)
				if f.Key != key {
					continue
				}
				if f.Kind == "bool" && value != "true" && value != "false" {
					return nil, fmt.Errorf("%s is true or false", key)
				}
				if f.Kind == "select" && !slices.Contains(f.Options, value) {
					return nil, fmt.Errorf("%s must be %s", key, list(f.Options))
				}
				return &Action{
					Title:   "Change " + f.Label,
					Verb:    "Saving",
					Details: []Detail{{"Server", s.Name}, {"Setting", key}, {"Now", f.Value}, {"New", value}, {"When", "After the next restart (a backup is kept)"}},
					Run: func(ctx context.Context) (string, error) {
						body := map[string]any{"values": map[string]string{key: value}}
						if err := env.API.Call(ctx, "games", http.MethodPut, serverPath(s, "/properties"), body, nil); err != nil {
							return "", err
						}
						return "Saved. Restart " + s.Name + " for it to apply.", nil
					},
				}, nil
			}
			return nil, fmt.Errorf("%q isn't a setting Home Tools changes; these are: %s", key, strings.Join(keys, ", "))
		},
	}
}

var steamID = regexp.MustCompile(`^7656119\d{10}$`)

func valheimListTool() Tool {
	return Tool{
		Name:        "valheim_list",
		Description: "Add someone to or remove them from a Valheim server's admins, whitelist (permitted) or ban list, by Steam profile link or SteamID64. The person confirms first.",
		Params: schema(map[string]any{
			"server": str("The server's name"),
			"list":   enum("Which list", "admins", "permitted", "banned"),
			"player": str("Steam profile link, custom URL name or 17-digit SteamID64"),
			"action": enum("Add or remove", "add", "remove"),
		}, "server", "list", "player", "action"),
		Label: "Looking them up on Steam",
		Plan: func(ctx context.Context, env Env, args json.RawMessage) (*Action, error) {
			var a struct{ Server, List, Player, Action string }
			if err := decode(args, &a); err != nil {
				return nil, err
			}
			names := map[string]string{"admins": "admins", "permitted": "whitelist", "banned": "ban list"}
			listName, ok := names[a.List]
			switch {
			case !ok:
				return nil, fmt.Errorf("list must be admins, permitted or banned")
			case a.Action != "add" && a.Action != "remove":
				return nil, fmt.Errorf("action must be add or remove")
			}
			s, err := findServer(ctx, env, a.Server)
			if err != nil {
				return nil, err
			}
			if s.Game != "valheim" {
				return nil, fmt.Errorf("%s isn't a Valheim server", s.Name)
			}
			var who struct {
				ID   string `json:"id"`
				Name string `json:"name"`
			}
			if err := env.API.Call(ctx, "games", http.MethodGet, "/api/steam/resolve?q="+url.QueryEscape(strings.TrimSpace(a.Player)), nil, &who); err != nil {
				return nil, err
			}
			if !steamID.MatchString(who.ID) {
				return nil, fmt.Errorf("Steam gave an unexpected ID")
			}
			title, method := "Add "+cmp(who.Name, who.ID)+" to the "+listName, http.MethodPut
			if a.Action == "remove" {
				title, method = "Remove "+cmp(who.Name, who.ID)+" from the "+listName, http.MethodDelete
			}
			return &Action{
				Title:   title,
				Verb:    "Saving",
				Details: []Detail{{"Server", s.Name}, {"Steam name", cmp(who.Name, "unknown")}, {"SteamID64", who.ID}, {"When", "After the next restart"}},
				Run: func(ctx context.Context) (string, error) {
					path := serverPath(s, "/valheim/lists/"+a.List+"/"+who.ID)
					if err := env.API.Call(ctx, "games", method, path, nil, nil); err != nil {
						return "", err
					}
					return "Saved. It applies after " + s.Name + " restarts.", nil
				},
			}, nil
		},
	}
}

// playtime answers "activity" for a Minecraft server from its saved logs
// (weeks of them). ok is false when the games tool can't read them (the
// server's folder isn't mounted): the caller falls back to this run's
// joins and leaves.
func playtime(ctx context.Context, env Env, s gameServer, days float64) (string, bool) {
	d := 30
	if days >= 1 {
		d = min(90, int(days+0.5))
	}
	var p struct {
		From    time.Time `json:"from"`
		Players []struct {
			Name     string    `json:"name"`
			Seconds  int64     `json:"seconds"`
			Sessions int       `json:"sessions"`
			LastSeen time.Time `json:"last_seen"`
			Online   bool      `json:"online"`
		} `json:"players"`
		Events []struct {
			At     time.Time `json:"at"`
			Player string    `json:"player"`
			Kind   string    `json:"kind"`
		} `json:"events"`
	}
	if err := env.API.Call(ctx, "games", http.MethodGet, serverPath(s, "/playtime?days="+strconv.Itoa(d)), nil, &p); err != nil {
		return "", false
	}
	loc := env.Now.Location()
	period := fmt.Sprintf("the last %d days", d)
	if d == 1 {
		period = "the last day"
	}
	if len(p.Players) == 0 {
		if p.From.IsZero() {
			return fmt.Sprintf("Nobody played on %s in %s (its saved logs have no joins).", s.Name, period), true
		}
		return fmt.Sprintf("Nobody played on %s in %s.", s.Name, period), true
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Who played in %s, most first:\n", period)
	for i, pl := range p.Players {
		if i == 10 {
			fmt.Fprintf(&b, "...and %d more\n", len(p.Players)-10)
			break
		}
		sessions := "1 time"
		if pl.Sessions != 1 {
			sessions = strconv.Itoa(pl.Sessions) + " times"
		}
		when := "last seen " + pl.LastSeen.In(loc).Format("Mon Jan 2 15:04")
		if pl.Online {
			when = "online now"
		}
		fmt.Fprintf(&b, "- %s: %s, on %s, %s\n", pl.Name, hours(pl.Seconds), sessions, when)
	}
	// The most recent one to leave (or still on) is who was on last.
	last := p.Players[0]
	for _, pl := range p.Players {
		if pl.Online != last.Online {
			if pl.Online {
				last = pl
			}
			continue
		}
		if pl.LastSeen.After(last.LastSeen) {
			last = pl
		}
	}
	if last.Online {
		fmt.Fprintf(&b, "On right now: %s\n", last.Name)
	} else {
		fmt.Fprintf(&b, "Last one on: %s, left %s\n", last.Name, last.LastSeen.In(loc).Format("Mon Jan 2 15:04"))
	}
	if len(p.Events) > 0 {
		b.WriteString("Latest joins and leaves:\n")
		for _, e := range p.Events[:min(len(p.Events), 8)] {
			verb := "joined"
			if e.Kind == "leave" {
				verb = "left"
			}
			fmt.Fprintf(&b, "%s: %s %s\n", e.At.In(loc).Format("Mon Jan 2 15:04"), e.Player, verb)
		}
	}
	return untrusted("playtime on "+s.Name+" from its saved logs", b.String()), true
}

// hours says a duration in seconds the way people do: "45 min", "3 h 20 min".
func hours(sec int64) string {
	m := sec / 60
	switch {
	case m < 1:
		return "under a minute"
	case m < 60:
		return fmt.Sprintf("%d min", m)
	case m%60 == 0:
		return fmt.Sprintf("%d h", m/60)
	}
	return fmt.Sprintf("%d h %d min", m/60, m%60)
}
