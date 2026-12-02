package chat

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"strings"
)

type plan struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Archived  bool   `json:"archived"`
	Exercises []any  `json:"exercises"`
}

func plans(ctx context.Context, env Env) ([]plan, error) {
	var all []plan
	if err := env.API.Call(ctx, "fitness", http.MethodGet, "/api/plans", nil, &all); err != nil {
		return nil, err
	}
	out := all[:0]
	for _, p := range all {
		if !p.Archived {
			out = append(out, p)
		}
	}
	return out, nil
}

func fitnessInfoTool() Tool {
	return Tool{
		Name:        "fitness_info",
		Description: "More about the person's training: the household's workout plans, their body weight history, or which muscles are getting stronger.",
		Params:      schema(map[string]any{"about": enum("What to look at", "plans", "weights", "strength")}, "about"),
		Label:       "Looking at your training",
		Read: func(ctx context.Context, env Env, args json.RawMessage) (string, error) {
			var a struct{ About string }
			if err := decode(args, &a); err != nil {
				return "", err
			}
			user := "/api/users/" + url.PathEscape(env.User.ID)
			var b strings.Builder
			switch a.About {
			case "plans":
				all, err := plans(ctx, env)
				if err != nil {
					return "", err
				}
				for _, p := range all {
					fmt.Fprintf(&b, "- %s (%d exercises)\n", p.Name, len(p.Exercises))
				}
				if len(all) == 0 {
					return "No plans yet.", nil
				}
				return untrusted("workout plans", b.String()), nil
			case "weights":
				var ws []struct {
					Date     string  `json:"date"`
					WeightKg float64 `json:"weight_kg"`
				}
				if err := env.API.Call(ctx, "fitness", http.MethodGet, user+"/weights", nil, &ws); err != nil {
					return "", err
				}
				if len(ws) == 0 {
					return "No body weight logged yet.", nil
				}
				for _, w := range ws[max(0, len(ws)-10):] {
					fmt.Fprintf(&b, "%s: %s\n", w.Date, showWeight(w.WeightKg, env.User.Units))
				}
				return b.String(), nil
			case "strength":
				var s struct {
					Muscles []struct {
						Muscle string  `json:"muscle"`
						Change float64 `json:"change"`
						Basis  string  `json:"basis"`
					} `json:"muscles"`
				}
				if err := env.API.Call(ctx, "fitness", http.MethodGet, user+"/strength", nil, &s); err != nil {
					return "", err
				}
				for _, m := range s.Muscles {
					if m.Basis == "" {
						continue // not trained enough to tell
					}
					pct := int(math.Round(m.Change * 100))
					trend := "holding steady"
					if pct >= 2 {
						trend = fmt.Sprintf("%d%% stronger", pct)
					} else if pct <= -2 {
						trend = fmt.Sprintf("%d%% weaker", -pct)
					}
					since := "than the 4 weeks before"
					if m.Basis == "since_start" {
						since = "since starting"
					}
					fmt.Fprintf(&b, "%s: %s %s\n", strings.ReplaceAll(m.Muscle, "_", " "), trend, since)
				}
				if b.Len() == 0 {
					return "Not enough finished workouts to see a trend yet.", nil
				}
				return b.String(), nil
			}
			return "", fmt.Errorf("about must be plans, weights or strength")
		},
	}
}

var weekdays = []string{"monday", "tuesday", "wednesday", "thursday", "friday", "saturday", "sunday"}

func setRoutineDayTool() Tool {
	return Tool{
		Name:        "set_routine_day",
		Description: "Change which workout plan the person does on a day of their weekly routine, or make it a rest day. The person confirms first.",
		Params: schema(map[string]any{
			"day":  enum("Day of the week", weekdays...),
			"plan": str("The plan's name, or rest"),
		}, "day", "plan"),
		Label: "Getting that ready",
		Plan: func(ctx context.Context, env Env, args json.RawMessage) (*Action, error) {
			var a struct{ Day, Plan string }
			if err := decode(args, &a); err != nil {
				return nil, err
			}
			day := strings.ToLower(strings.TrimSpace(a.Day))
			if !containsStr(weekdays, day) {
				return nil, fmt.Errorf("day must be a weekday name, like monday")
			}
			path := "/api/users/" + url.PathEscape(env.User.ID) + "/fitness"
			var profile map[string]any
			if err := env.API.Call(ctx, "fitness", http.MethodGet, path, nil, &profile); err != nil {
				if notFound(err) {
					return nil, fmt.Errorf("%s hasn't set up Fitness yet; open the Fitness tool first", env.User.Name)
				}
				return nil, err
			}
			all, err := plans(ctx, env)
			if err != nil {
				return nil, err
			}
			name := map[string]string{}
			for _, p := range all {
				name[p.ID] = p.Name
			}
			want := strings.TrimSpace(a.Plan)
			planID, newName := "", "Rest"
			if !strings.EqualFold(want, "rest") && !strings.EqualFold(want, "rest day") {
				var names []string
				for _, p := range all {
					names = append(names, p.Name)
					if strings.EqualFold(p.Name, want) || p.ID == want {
						planID, newName = p.ID, p.Name
					}
				}
				if planID == "" {
					return nil, fmt.Errorf("no plan called %q; the plans are %s", want, list(names))
				}
			}
			sched, _ := profile["schedule"].(map[string]any)
			now := "Rest"
			if id, ok := sched[day].(string); ok {
				now = cmp(name[id], id)
			}
			title := strings.ToUpper(day[:1]) + day[1:]
			return &Action{
				Title:   "Change your " + title,
				Verb:    "Saving",
				Details: []Detail{{"Profile", env.User.Name}, {"Day", title}, {"Now", now}, {"New", newName}},
				Run: func(ctx context.Context) (string, error) {
					var fresh map[string]any // re-read: the routine may have changed since
					if err := env.API.Call(ctx, "fitness", http.MethodGet, path, nil, &fresh); err != nil {
						return "", err
					}
					s, _ := fresh["schedule"].(map[string]any)
					if s == nil {
						s = map[string]any{}
					}
					if planID == "" {
						delete(s, day)
					} else {
						s[day] = planID
					}
					fresh["schedule"] = s
					if err := env.API.Call(ctx, "fitness", http.MethodPut, path, fresh, nil); err != nil {
						return "", err
					}
					return title + " is now " + newName + ".", nil
				},
			}, nil
		},
	}
}

func containsStr(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
