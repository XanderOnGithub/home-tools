package chat

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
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
	Busy      string `json:"busy"`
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
	ref = strings.TrimSpace(ref)
	var byGame []gameServer
	for _, s := range all {
		if strings.EqualFold(s.ID, ref) || strings.EqualFold(s.Name, ref) {
			return s, nil
		}
		if strings.EqualFold(s.Game, ref) || strings.EqualFold(s.Game+" server", ref) {
			byGame = append(byGame, s)
		}
	}
	if len(byGame) == 1 {
		return byGame[0], nil
	}
	names := make([]string, len(all))
	for i, s := range all {
		names[i] = s.Name
	}
	return gameServer{}, fmt.Errorf("no single server called %q; the servers are %s", ref, list(names))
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
		Description: "Start, stop or restart a game server. The person confirms before it happens.",
		Params: schema(map[string]any{
			"server": str("The server's name"),
			"action": enum("What to do", "start", "stop", "restart"),
		}, "server", "action"),
		Label: "Getting that ready",
		Plan: func(ctx context.Context, env Env, args json.RawMessage) (*Action, error) {
			var a struct{ Server, Action string }
			if err := decode(args, &a); err != nil {
				return nil, err
			}
			verbs := map[string][2]string{"start": {"Start", "Starting"}, "stop": {"Stop", "Stopping"}, "restart": {"Restart", "Restarting"}}
			verb, ok := verbs[a.Action]
			if !ok {
				return nil, fmt.Errorf("action must be start, stop or restart")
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

func minecraftWhitelistTool() Tool {
	return Tool{
		Name:        "minecraft_whitelist",
		Description: "Add a player to a Minecraft server's whitelist or remove them. The person confirms first.",
		Params: schema(map[string]any{
			"server": str("The server's name"),
			"player": str("Minecraft username"),
			"action": enum("Add or remove", "add", "remove"),
		}, "server", "player", "action"),
		Label: "Getting that ready",
		Plan: func(ctx context.Context, env Env, args json.RawMessage) (*Action, error) {
			var a struct{ Server, Player, Action string }
			if err := decode(args, &a); err != nil {
				return nil, err
			}
			if a.Action != "add" && a.Action != "remove" {
				return nil, fmt.Errorf("action must be add or remove")
			}
			if !mcName.MatchString(a.Player) {
				return nil, fmt.Errorf("%q isn't a Minecraft username (3–16 letters, digits or _)", a.Player)
			}
			s, err := findServer(ctx, env, a.Server)
			if err != nil {
				return nil, err
			}
			if !s.Whitelist {
				return nil, fmt.Errorf("%s's whitelist can't be changed from Home Tools", s.Name)
			}
			title, method := "Add "+a.Player+" to the whitelist", http.MethodPut
			if a.Action == "remove" {
				title, method = "Remove "+a.Player+" from the whitelist", http.MethodDelete
			}
			id, player := s.ID, a.Player
			return &Action{
				Title:   title,
				Verb:    "Saving",
				Details: []Detail{{"Server", s.Name}, {"Player", player}},
				Run: func(ctx context.Context) (string, error) {
					var out struct {
						RestartNeeded bool `json:"restart_needed"`
					}
					path := "/api/servers/" + url.PathEscape(id) + "/whitelist/" + url.PathEscape(player)
					if err := env.API.Call(ctx, "games", method, path, nil, &out); err != nil {
						return "", err
					}
					msg := "Done: " + player + " is on the whitelist."
					if method == http.MethodDelete {
						msg = "Done: " + player + " is off the whitelist."
					}
					if out.RestartNeeded {
						msg += " It applies after the next restart."
					}
					return msg, nil
				},
			}, nil
		},
	}
}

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
