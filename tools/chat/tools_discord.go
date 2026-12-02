package chat

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"unicode/utf8"
)

// botView is the part of the Discord tool's GET /api/bot the chat uses.
type botView struct {
	Connected bool   `json:"connected"`
	Error     string `json:"error"`
	User      string `json:"user"`
	Status    string `json:"status"`
	Persona   struct {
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
		Description: "Show the Discord bot: online or not, today's name, its status, and the channels it can post in.",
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
			return b.String(), nil
		},
	}
}

func discordSendTool() Tool {
	return Tool{
		Name:        "discord_send",
		Description: "Post a message as the Discord bot in a channel. The person confirms first.",
		Params: schema(map[string]any{
			"channel": str("The channel's name, like general"),
			"message": str("The exact text to post"),
		}, "channel", "message"),
		Label: "Getting that ready",
		Plan: func(ctx context.Context, env Env, args json.RawMessage) (*Action, error) {
			var a struct{ Channel, Message string }
			if err := decode(args, &a); err != nil {
				return nil, err
			}
			text := strings.TrimSpace(a.Message)
			switch {
			case text == "":
				return nil, fmt.Errorf("the message is empty")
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
			return &Action{
				Title:   "Post in #" + ch.name,
				Verb:    "Posting",
				Details: []Detail{{"Discord server", ch.guild}, {"Channel", "#" + ch.name}, {"Message", text}},
				Run: func(ctx context.Context) (string, error) {
					body := map[string]any{"channel_id": ch.id, "message": text}
					if err := env.API.Call(ctx, "discord", http.MethodPost, "/api/send", body, nil); err != nil {
						return "", err
					}
					return "Posted in #" + ch.name + ".", nil
				},
			}, nil
		},
	}
}
