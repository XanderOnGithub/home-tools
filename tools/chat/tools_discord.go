package chat

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// botView is the part of the Discord tool's GET /api/bot the chat uses.
type botView struct {
	Connected bool   `json:"connected"`
	Error     string `json:"error"`
	User      string `json:"user"`
	Status    string `json:"status"`
	NextPoll  string `json:"next_poll"`
	Usage     []struct {
		At      time.Time `json:"at"`
		Name    string    `json:"name"`
		Command string    `json:"command"`
	} `json:"usage"`
	Requests []struct {
		UserID  string    `json:"user_id"`
		Name    string    `json:"name"`
		Command string    `json:"command"`
		At      time.Time `json:"at"`
	} `json:"requests"`
	Persona struct {
		Name string `json:"name"`
	} `json:"persona"`
	Guilds []struct {
		ID       string `json:"id"`
		Name     string `json:"name"`
		Channels []struct {
			ID      string `json:"id"`
			Name    string `json:"name"`
			CanPost bool   `json:"can_post"`
		} `json:"channels"`
	} `json:"guilds"`
}

func bot(ctx context.Context, env Env) (botView, error) {
	var v botView
	return v, env.API.Call(ctx, "discord", http.MethodGet, "/api/bot", nil, &v)
}

func discordBotTool() Tool {
	return Tool{
		Name:        "discord_bot",
		Description: "Show the Discord bot: online or not, today's name, status, channels, features on or off, verified people, who asked it for access, and who used which command lately.",
		Params:      schema(map[string]any{}),
		Label:       "Checking the Discord bot",
		Read: func(ctx context.Context, env Env, args json.RawMessage) (string, error) {
			if err := decode(args, &struct{}{}); err != nil {
				return "", err
			}
			v, err := bot(ctx, env)
			if err != nil {
				return "", err
			}
			if !v.Connected {
				return "The bot is offline. " + v.Error, nil
			}
			var b strings.Builder
			fmt.Fprintf(&b, "The bot is online as %s; today's name is %s.\n", v.User, v.Persona.Name)
			if v.Status != "" {
				fmt.Fprintf(&b, "Its status: %q\n", v.Status)
			}
			for _, g := range v.Guilds {
				var chans []string
				for _, c := range g.Channels {
					if c.CanPost {
						chans = append(chans, "#"+c.Name)
					}
				}
				fmt.Fprintf(&b, "In %s, it can post in %s.\n", g.Name, list(chans))
			}
			cfg, err := discordConfig(ctx, env)
			if err != nil {
				return "", err
			}
			var on, off []string
			for _, f := range features {
				if feat, _ := cfg["features"].(map[string]any)[f[0]].(map[string]any); feat["enabled"] == true {
					on = append(on, f[1])
				} else {
					off = append(off, f[1])
				}
			}
			fmt.Fprintf(&b, "Features on: %s. Off: %s.\n", list(on), list(off))
			if v.NextPoll != "" {
				if t, err := time.Parse(time.RFC3339, v.NextPoll); err == nil {
					fmt.Fprintf(&b, "Next scheduled poll: %s.\n", t.In(env.Now.Location()).Format("Mon Jan 2 15:04"))
				}
			}
			var people []string
			for _, p := range verified(cfg) {
				people = append(people, p["name"].(string))
			}
			fmt.Fprintf(&b, "Verified (may /restart and /whitelist): %s.\n", list(people))
			if len(v.Requests) == 0 {
				b.WriteString("Nobody is waiting for access.\n")
			}
			var asks strings.Builder
			for _, r := range v.Requests {
				fmt.Fprintf(&asks, "%s tried /%s on %s\n", r.Name, r.Command, r.At.In(env.Now.Location()).Format("Jan 2 15:04"))
			}
			if asks.Len() > 0 {
				b.WriteString(untrusted("people who asked the bot for access", asks.String()))
			}
			var used strings.Builder
			for _, u := range v.Usage[:min(len(v.Usage), 15)] {
				fmt.Fprintf(&used, "%s: %s ran %s\n", u.At.In(env.Now.Location()).Format("Mon Jan 2 15:04"), u.Name, u.Command)
			}
			if used.Len() == 0 {
				b.WriteString("Nobody has used a command since this was recorded.\n")
			} else {
				b.WriteString(untrusted("commands people ran, newest first", used.String()))
			}
			return b.String(), nil
		},
	}
}

func discordSendTool() Tool {
	return Tool{
		Name:        "discord_send",
		Description: "Post a message, a poll, or both as the Discord bot in a channel. The person confirms first.",
		Params: schema(map[string]any{
			"channel":      str("The channel's name, like general"),
			"message":      str("The exact text to post; can be empty with a poll"),
			"poll":         str("Optional poll question"),
			"poll_answers": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "2 to 10 answers, with a poll"},
		}, "channel"),
		Label: "Getting that ready",
		Plan: func(ctx context.Context, env Env, args json.RawMessage) (*Action, error) {
			var a struct {
				Channel, Message, Poll string
				Answers                []string `json:"poll_answers"`
			}
			if err := decode(args, &a); err != nil {
				return nil, err
			}
			text, question := strings.TrimSpace(a.Message), strings.TrimSpace(a.Poll)
			var answers []string
			for _, ans := range a.Answers {
				if ans = strings.TrimSpace(ans); ans != "" {
					answers = append(answers, ans)
				}
			}
			switch {
			case text == "" && question == "":
				return nil, fmt.Errorf("give a message, a poll, or both")
			case question != "" && (len(answers) < 2 || len(answers) > 10):
				return nil, fmt.Errorf("a poll needs 2 to 10 poll_answers")
			case utf8.RuneCountInString(question) > 300:
				return nil, fmt.Errorf("the poll question is over 300 characters")
			case utf8.RuneCountInString(text) > 2000:
				return nil, fmt.Errorf("the message is over Discord's 2000 characters")
			}
			v, err := bot(ctx, env)
			if err != nil {
				return nil, err
			}
			if !v.Connected {
				return nil, fmt.Errorf("the bot is offline, so it can't post")
			}
			want := strings.TrimPrefix(strings.TrimSpace(a.Channel), "#")
			type match struct{ id, guild, name string }
			var found []match
			var all []string
			for _, g := range v.Guilds {
				for _, c := range g.Channels {
					if !c.CanPost {
						continue
					}
					all = append(all, "#"+c.Name)
					if strings.EqualFold(c.Name, want) {
						found = append(found, match{c.ID, g.Name, c.Name})
					}
				}
			}
			switch len(found) {
			case 0:
				return nil, fmt.Errorf("the bot can't post in a channel called %q; it can post in %s", want, list(all))
			case 1:
			default:
				return nil, fmt.Errorf("more than one Discord server has #%s; ask which server", want)
			}
			ch := found[0]
			details := []Detail{{"Discord server", ch.guild}, {"Channel", "#" + ch.name}}
			body := map[string]any{"channel_id": ch.id}
			if text != "" {
				details = append(details, Detail{"Message", text})
				body["message"] = text
			}
			if question != "" {
				details = append(details, Detail{"Poll", question}, Detail{"Answers", strings.Join(answers, " · ")}, Detail{"Open for", "1 day"})
				body["poll"] = map[string]any{"question": question, "answers": answers, "duration_hours": 24}
			}
			return &Action{
				Title:   "Post in #" + ch.name,
				Verb:    "Posting",
				Details: details,
				Run: func(ctx context.Context) (string, error) {
					if err := env.API.Call(ctx, "discord", http.MethodPost, "/api/send", body, nil); err != nil {
						return "", err
					}
					return "Posted in #" + ch.name + ".", nil
				},
			}, nil
		},
	}
}

// features are the bot's switches: config key, what people call it.
var features = [][2]string{{"poll", "scheduled polls"}, {"status", "bot status"}, {"blob", "/blob"}}

// discordConfig reads the bot's settings as plain JSON, so a change can
// send back exactly what came (the API decodes strictly) with one field
// edited and the revision it was based on.
func discordConfig(ctx context.Context, env Env) (map[string]any, error) {
	var cfg map[string]any
	return cfg, env.API.Call(ctx, "discord", http.MethodGet, "/api/config", nil, &cfg)
}

func verified(cfg map[string]any) []map[string]any {
	var out []map[string]any
	list, _ := cfg["verified"].([]any)
	for _, p := range list {
		if m, ok := p.(map[string]any); ok {
			if _, ok := m["name"].(string); ok {
				out = append(out, m)
			}
		}
	}
	return out
}

func discordManageTool() Tool {
	return Tool{
		Name:        "discord_manage",
		Description: "Change the Discord bot: verify someone who asked for access, dismiss their request, unverify someone, turn a feature on or off, or post the scheduled poll now. The person confirms first.",
		Params: schema(map[string]any{
			"action":  enum("What to do", "verify", "dismiss", "unverify", "feature_on", "feature_off", "poll_now"),
			"person":  str("For verify, dismiss, unverify: their name"),
			"feature": enum("For feature_on or feature_off", "poll", "status", "blob"),
		}, "action"),
		Label: "Getting that ready",
		Plan: func(ctx context.Context, env Env, args json.RawMessage) (*Action, error) {
			var a struct{ Action, Person, Feature string }
			if err := decode(args, &a); err != nil {
				return nil, err
			}
			switch a.Action {
			case "poll_now":
				return &Action{
					Title: "Post the next poll now", Verb: "Posting",
					Details: []Detail{{"What", "The next question from the poll packs, in the poll channel"}},
					Run: func(ctx context.Context) (string, error) {
						if err := env.API.Call(ctx, "discord", http.MethodPost, "/api/poll", nil, nil); err != nil {
							return "", err
						}
						return "Posted the poll.", nil
					},
				}, nil
			case "feature_on", "feature_off":
				i := slices.IndexFunc(features, func(f [2]string) bool { return f[0] == a.Feature })
				if i < 0 {
					return nil, fmt.Errorf("feature must be poll, status or blob")
				}
				on := a.Action == "feature_on"
				return &Action{
					Title:   map[bool]string{true: "Turn on ", false: "Turn off "}[on] + features[i][1],
					Verb:    "Saving",
					Details: []Detail{{"Feature", features[i][1]}, {"Now", map[bool]string{true: "On", false: "Off"}[on]}},
					Run: editConfig(env, func(cfg map[string]any) error {
						feats, _ := cfg["features"].(map[string]any)
						f, ok := feats[a.Feature].(map[string]any)
						if !ok {
							return fmt.Errorf("the bot has no %s feature", a.Feature)
						}
						f["enabled"] = on
						return nil
					}, "Saved."),
				}, nil
			case "verify", "dismiss", "unverify":
			default:
				return nil, fmt.Errorf("unknown action %q", a.Action)
			}
			want := strings.TrimSpace(a.Person)
			if a.Action == "unverify" {
				cfg, err := discordConfig(ctx, env)
				if err != nil {
					return nil, err
				}
				var names []string
				for _, p := range verified(cfg) {
					name := p["name"].(string)
					names = append(names, name)
					if strings.EqualFold(name, want) {
						id := p["user_id"]
						return &Action{
							Title: "Unverify " + name, Verb: "Saving",
							Details: []Detail{{"Person", name}, {"After", "They can't use /restart or /whitelist"}},
							Run: editConfig(env, func(cfg map[string]any) error {
								list, _ := cfg["verified"].([]any)
								cfg["verified"] = slices.DeleteFunc(list, func(p any) bool { m, _ := p.(map[string]any); return m["user_id"] == id })
								return nil
							}, name+" is no longer verified."),
						}, nil
					}
				}
				return nil, fmt.Errorf("nobody verified is called %q; verified: %s", want, list(names))
			}
			v, err := bot(ctx, env)
			if err != nil {
				return nil, err
			}
			var names []string
			for _, r := range v.Requests {
				names = append(names, r.Name)
				if !strings.EqualFold(r.Name, want) {
					continue
				}
				id, name := r.UserID, r.Name
				if a.Action == "dismiss" {
					return &Action{
						Title: "Dismiss " + name + "'s request", Verb: "Dismissing",
						Details: []Detail{{"Person", name}, {"Asked for", "/" + r.Command}},
						Run: func(ctx context.Context) (string, error) {
							if err := env.API.Call(ctx, "discord", http.MethodDelete, "/api/requests/"+url.PathEscape(id), nil, nil); err != nil {
								return "", err
							}
							return "Dismissed.", nil
						},
					}, nil
				}
				return &Action{
					Title: "Verify " + name, Verb: "Saving",
					Details: []Detail{{"Person", name}, {"Asked for", "/" + r.Command}, {"After", "They can use /restart and /whitelist"}},
					Run: editConfig(env, func(cfg map[string]any) error {
						list, _ := cfg["verified"].([]any)
						cfg["verified"] = append(list, map[string]any{"user_id": id, "name": name})
						return nil
					}, name+" is verified."),
				}, nil
			}
			return nil, fmt.Errorf("nobody called %q asked for access; waiting: %s", want, list(names))
		},
	}
}

// editConfig returns a Run that reads the bot's settings fresh, edits
// them and saves them (a 409 means someone saved in between: try again).
func editConfig(env Env, edit func(map[string]any) error, done string) func(context.Context) (string, error) {
	return func(ctx context.Context) (string, error) {
		cfg, err := discordConfig(ctx, env)
		if err != nil {
			return "", err
		}
		if err := edit(cfg); err != nil {
			return "", err
		}
		if err := env.API.Call(ctx, "discord", http.MethodPut, "/api/config", cfg, nil); err != nil {
			return "", err
		}
		return done, nil
	}
}
