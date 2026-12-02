package chat

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/XanderOnGithub/home-tools/internal/users"
)

const lbPerKg = 2.20462

func workoutTool() Tool {
	return Tool{
		Name:        "workout_summary",
		Description: "The person's workouts: today's plan, their weekly routine, recent workouts, muscles that need rest, and latest body weight.",
		Params:      schema(map[string]any{}),
		Label:       "Looking at your workouts",
		Read: func(ctx context.Context, env Env, args json.RawMessage) (string, error) {
			if err := decode(args, &struct{}{}); err != nil {
				return "", err
			}
			user := "/api/users/" + url.PathEscape(env.User.ID)
			var (
				profile struct {
					Schedule map[string]string `json:"schedule"`
				}
				plans []struct {
					ID        string `json:"id"`
					Name      string `json:"name"`
					Exercises []any  `json:"exercises"`
				}
				sessions []struct {
					PlanID    string    `json:"plan_id"`
					StartedAt time.Time `json:"started_at"`
					EndedAt   time.Time `json:"ended_at"`
					Archived  bool      `json:"archived"`
					Entries   []struct {
						Sets []any `json:"sets"`
					} `json:"entries"`
				}
				recovery []struct {
					Muscle  string    `json:"muscle"`
					State   string    `json:"state"`
					ReadyAt time.Time `json:"ready_at"`
				}
				weights []struct {
					Date     string  `json:"date"`
					WeightKg float64 `json:"weight_kg"`
				}
			)
			if err := env.API.Call(ctx, "fitness", http.MethodGet, user+"/fitness", nil, &profile); err != nil && !notFound(err) {
				return "", err
			}
			for _, c := range []struct {
				path string
				out  any
			}{{"/api/plans", &plans}, {user + "/sessions?limit=5", &sessions}, {user + "/recovery", &recovery}, {user + "/weights", &weights}} {
				if err := env.API.Call(ctx, "fitness", http.MethodGet, c.path, nil, c.out); err != nil {
					return "", err
				}
			}
			planName := map[string]string{}
			for _, p := range plans {
				planName[p.ID] = fmt.Sprintf("%s (%d exercises)", p.Name, len(p.Exercises))
			}
			now := env.Now
			var b strings.Builder
			day := strings.ToLower(now.Weekday().String())
			if len(profile.Schedule) == 0 {
				b.WriteString("No weekly routine set up yet (Fitness → Plans).\n")
			} else if id, ok := profile.Schedule[day]; ok {
				fmt.Fprintf(&b, "Today (%s): %s.\n", now.Weekday(), cmp(planName[id], id))
			} else {
				fmt.Fprintf(&b, "Today (%s) is a rest day.\n", now.Weekday())
			}
			if len(profile.Schedule) > 0 {
				var week []string
				for _, d := range []time.Weekday{1, 2, 3, 4, 5, 6, 0} {
					if id, ok := profile.Schedule[strings.ToLower(d.String())]; ok {
						week = append(week, d.String()[:3]+" "+strings.SplitN(cmp(planName[id], id), " (", 2)[0])
					}
				}
				b.WriteString("Routine: " + strings.Join(week, ", ") + ".\n")
			}
			shown := 0
			for _, s := range sessions {
				if s.Archived || shown == 3 {
					continue
				}
				shown++
				sets := 0
				for _, e := range s.Entries {
					sets += len(e.Sets)
				}
				name := strings.SplitN(cmp(planName[s.PlanID], "Empty workout"), " (", 2)[0]
				when := s.StartedAt.In(now.Location()).Format("Mon Jan 2")
				if s.EndedAt.IsZero() {
					fmt.Fprintf(&b, "In progress: %s, started %s, %d sets so far.\n", name, when, sets)
				} else {
					fmt.Fprintf(&b, "Workout %s: %s, %d sets.\n", when, name, sets)
				}
			}
			if shown == 0 {
				b.WriteString("No workouts logged yet.\n")
			}
			var rest, recovering []string
			for _, m := range recovery {
				name := strings.ReplaceAll(m.Muscle, "_", " ")
				switch m.State {
				case "rest":
					if !m.ReadyAt.IsZero() {
						name += " (ready " + m.ReadyAt.In(now.Location()).Format("Mon") + ")"
					}
					rest = append(rest, name)
				case "recovering":
					recovering = append(recovering, name)
				}
			}
			if len(rest)+len(recovering) == 0 {
				b.WriteString("Every muscle is ready to train.\n")
			} else {
				fmt.Fprintf(&b, "Needs rest: %s. Recovering: %s.\n", list(rest), list(recovering))
			}
			if n := len(weights); n > 0 {
				fmt.Fprintf(&b, "Latest body weight: %s on %s.\n", showWeight(weights[n-1].WeightKg, env.User.Units), weights[n-1].Date)
			}
			return b.String(), nil
		},
	}
}

// showWeight formats kg in the person's units.
func showWeight(kg float64, units users.Units) string {
	if units == users.UnitsImperial {
		return fmt.Sprintf("%.1f lb", kg*lbPerKg)
	}
	return fmt.Sprintf("%.1f kg", kg)
}

func logWeightTool() Tool {
	return Tool{
		Name:        "log_body_weight",
		Description: "Log the person's body weight for today. The person confirms first.",
		Params: schema(map[string]any{
			"weight": map[string]any{"type": "number", "description": "The weight"},
			"unit":   enum("kg or lb; leave out to use the person's usual unit", "kg", "lb"),
		}, "weight"),
		Label: "Getting that ready",
		Plan: func(ctx context.Context, env Env, args json.RawMessage) (*Action, error) {
			var a struct {
				Weight float64
				Unit   string
			}
			if err := decode(args, &a); err != nil {
				return nil, err
			}
			if a.Unit == "" {
				a.Unit = "kg"
				if env.User.Units == users.UnitsImperial {
					a.Unit = "lb"
				}
			}
			kg := a.Weight
			switch a.Unit {
			case "kg":
			case "lb":
				kg = a.Weight / lbPerKg
			default:
				return nil, fmt.Errorf("unit must be kg or lb")
			}
			if kg < 20 || kg > 350 {
				return nil, fmt.Errorf("%g %s doesn't look like a body weight", a.Weight, a.Unit)
			}
			kg = math.Round(kg*100) / 100
			date := env.Now.Format(time.DateOnly)
			path := "/api/users/" + url.PathEscape(env.User.ID) + "/weights/" + date
			return &Action{
				Title:   "Log your weight",
				Verb:    "Saving",
				Details: []Detail{{"Profile", env.User.Name}, {"Date", env.Now.Format("Monday, Jan 2")}, {"Weight", showWeight(kg, env.User.Units)}},
				Run: func(ctx context.Context) (string, error) {
					body := map[string]any{"date": date, "weight_kg": kg}
					if err := env.API.Call(ctx, "fitness", http.MethodPut, path, body, nil); err != nil {
						return "", err
					}
					return "Logged " + showWeight(kg, env.User.Units) + " for today.", nil
				},
			}, nil
		},
	}
}
