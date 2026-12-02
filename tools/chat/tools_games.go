package chat

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
)

// gameServer is the part of the games API's server view the chat uses.
type gameServer struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Game     string `json:"game"`
	Archived bool   `json:"archived"`
	State    *struct {
		Running   bool      `json:"running"`
		Status    string    `json:"status"`
		StartedAt time.Time `json:"started_at"`
	} `json:"state"`
	Error   string `json:"error"`
	Players *struct {
		Online int      `json:"online"`
		Max    int      `json:"max"`
		Names  []string `json:"names"`
	} `json:"players"`
	Whitelist bool   `json:"whitelist"`
	Console   bool   `json:"console"` // Minecraft with RCON: player and world changes work
	Busy      string `json:"busy"`
	Activity  []struct {
		At     time.Time `json:"at"`
		Player string    `json:"player"`
		Kind   string    `json:"kind"`
	} `json:"activity"`
}

func (s gameServer) running() bool { return s.State != nil && s.State.Running }

func (s gameServer) online() int {
	if s.Players == nil {
		return 0
	}
	return s.Players.Online
}

func servers(ctx context.Context, env Env) ([]gameServer, error) {
	var all []gameServer
	if err := env.API.Call(ctx, "games", http.MethodGet, "/api/servers", nil, &all); err != nil {
		return nil, err
	}
	out := all[:0]
	for _, s := range all {
		if !s.Archived {
			out = append(out, s)
		}
	}
	return out, nil
}

// findServer resolves what the model called a server: its ID, its name,
// or its game when only one server runs it. Never a guess: anything
// else is an error that lists the real ones.
func findServer(ctx context.Context, env Env, ref string) (gameServer, error) {
	all, err := servers(ctx, env)
	if err != nil {
		return gameServer{}, err
	}
	if s, ok := matchServer(all, ref); ok {
		return s, nil
	}
	names := make([]string, len(all))
	for i, s := range all {
		names[i] = s.Name
	}
	return gameServer{}, fmt.Errorf("no single server called %q; the servers are %s", ref, list(names))
}

// matchServer finds the one server ref means, from strictest to
// loosest: its ID or name; its game ("minecraft") when there's one of
// that game; then words: "the Starport Minecraft server" matches a
// server named "Starport" (its name inside ref, or ref inside its name),
// narrowed by the game if ref names one. Never a guess between two.
func matchServer(all []gameServer, ref string) (gameServer, bool) {
	ref = strings.TrimSpace(ref)
	var byGame []gameServer
	for _, s := range all {
		if strings.EqualFold(s.ID, ref) || strings.EqualFold(s.Name, ref) {
			return s, true
		}
		if strings.EqualFold(s.Game, ref) || strings.EqualFold(s.Game+" server", ref) {
			byGame = append(byGame, s)
		}
	}
	if len(byGame) == 1 {
		return byGame[0], true
	}
	words := func(x string) string {
		x = strings.ToLower(x)
		x = strings.NewReplacer("-", " ", "_", " ", "'s", "").Replace(x)
		f := slices.DeleteFunc(strings.Fields(x), func(w string) bool { return w == "the" || w == "server" || w == "servers" })
		return " " + strings.Join(f, " ") + " "
	}
	r := words(ref)
	if strings.TrimSpace(r) == "" {
		return gameServer{}, false
	}
	var hits, games []gameServer
	for _, s := range all {
		g := " " + s.Game + " "
		if strings.Contains(r, g) {
			games = append(games, s)
		}
		for _, n := range []string{words(s.Name), words(s.ID)} {
			if strings.TrimSpace(n) == "" || strings.TrimSpace(n) == s.Game {
				continue
			}
			if strings.Contains(r, n) || strings.Contains(n, r) {
				hits = append(hits, s)
				break
			}
		}
	}
	if len(hits) > 1 && len(games) > 0 { // two Starports: the game decides
		hits = slices.DeleteFunc(hits, func(s gameServer) bool { return !strings.Contains(r, " "+s.Game+" ") })
	}
	if len(hits) == 1 {
		return hits[0], true
	}
	if len(hits) == 0 && len(games) == 1 { // "my minecraft world"
		return games[0], true
	}
	return gameServer{}, false
}

func gameServersTool() Tool {
	return Tool{
		Name:        "game_servers",
		Description: "List the game servers: running or stopped, uptime and who is online.",
		Params:      schema(map[string]any{}),
		Label:       "Checking the game servers",
		Read: func(ctx context.Context, env Env, args json.RawMessage) (string, error) {
			if err := decode(args, &struct{}{}); err != nil {
				return "", err
			}
			all, err := servers(ctx, env)
			if err != nil {
				return "", err
			}
			if len(all) == 0 {
				return "There are no game servers yet.", nil
			}
			var b strings.Builder
			for _, s := range all {
				fmt.Fprintf(&b, "- %s (%s): ", s.Name, s.Game)
				switch {
				case s.Error != "":
					b.WriteString("unknown, " + s.Error)
				case s.running():
					fmt.Fprintf(&b, "running for %s", since(s.State.StartedAt, env.Now))
					if p := s.Players; p != nil {
						fmt.Fprintf(&b, ", %d of %d online", p.Online, p.Max)
						if len(p.Names) > 0 {
							b.WriteString(": " + strings.Join(p.Names, ", "))
						}
					}
				default:
					b.WriteString("stopped")
				}
				if s.Busy != "" {
					b.WriteString(" (busy: " + s.Busy + " in progress)")
				}
				b.WriteString("\n")
			}
			return b.String(), nil
		},
	}
}

func manageGameServerTool() Tool {
	return Tool{
		Name:        "manage_game_server",
		Description: "Start, stop, restart or rename a game server. Call it whenever they ask for one of these: it shows them a Confirm card, and nothing happens until they press it.",
		Params: schema(map[string]any{
			"server":   str("The server's name"),
			"action":   enum("What to do", "start", "stop", "restart", "rename"),
			"new_name": str("Only for rename: the new name"),
		}, "server", "action"),
		Label: "Getting that ready",
		Plan: func(ctx context.Context, env Env, args json.RawMessage) (*Action, error) {
			var a struct {
				Server, Action string
				NewName        string `json:"new_name"`
			}
			if err := decode(args, &a); err != nil {
				return nil, err
			}
			if a.Action == "rename" {
				return renameServer(ctx, env, a.Server, a.NewName)
			}
			verbs := map[string][2]string{"start": {"Start", "Starting"}, "stop": {"Stop", "Stopping"}, "restart": {"Restart", "Restarting"}}
			verb, ok := verbs[a.Action]
			if !ok {
				return nil, fmt.Errorf("action must be start, stop, restart or rename")
			}
			s, err := findServer(ctx, env, a.Server)
			if err != nil {
				return nil, err
			}
			switch {
			case s.Busy != "":
				return nil, fmt.Errorf("%s is busy (%s in progress); try again in a minute", s.Name, s.Busy)
			case a.Action == "start" && s.running():
				return nil, fmt.Errorf("%s is already running", s.Name)
			case a.Action != "start" && !s.running():
				return nil, fmt.Errorf("%s isn't running", s.Name)
			}
			act := &Action{
				Title:   verb[0] + " " + s.Name,
				Verb:    verb[1],
				Details: []Detail{{"Server", s.Name}, {"Game", s.Game}},
			}
			if a.Action != "start" {
				act.Details = append(act.Details, Detail{"Players online", fmt.Sprint(s.online())})
				if n := s.online(); n > 0 {
					act.Warning = plural(n, "person is", "people are") + " playing; they'll be disconnected."
				}
			}
			id, action := s.ID, a.Action
			act.Run = func(ctx context.Context) (string, error) {
				if err := env.API.Call(ctx, "games", http.MethodPost, "/api/servers/"+url.PathEscape(id)+"/"+action, nil, nil); err != nil {
					return "", err
				}
				return map[string]string{"start": "Started", "stop": "Stopped", "restart": "Restarted"}[action] + " " + s.Name + ".", nil
			}
			return act, nil
		},
	}
}

// mcName is Minecraft's username rule (the games API checks it too).
var mcName = regexp.MustCompile(`^[A-Za-z0-9_]{3,16}$`)

// since is a rough duration for people: "3 hours", "12 minutes".
func since(t, now time.Time) string {
	d := now.Sub(t)
	switch {
	case t.IsZero():
		return "a while"
	case d < time.Hour:
		return plural(int(d.Minutes()), "minute", "minutes")
	case d < 48*time.Hour:
		return plural(int(d.Hours()), "hour", "hours")
	}
	return plural(int(d.Hours()/24), "day", "days")
}
