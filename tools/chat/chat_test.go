package chat

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/XanderOnGithub/home-tools/internal/users"
)

// fakeModel answers with scripted replies and records what it was sent.
type fakeModel struct {
	replies []Message
	seen    [][]Message
}

func (f *fakeModel) Name() string                { return "fake" }
func (f *fakeModel) Check(context.Context) error { return nil }
func (f *fakeModel) Chat(_ context.Context, msgs []Message, _ []Spec, onToken func(string)) (Message, error) {
	f.seen = append(f.seen, append([]Message(nil), msgs...))
	if len(f.seen) > len(f.replies) {
		return Message{}, errors.New("no more replies")
	}
	r := f.replies[len(f.seen)-1]
	if r.Content != "" {
		onToken(r.Content)
	}
	return r, nil
}

func call(name, args string) Message {
	var c ToolCall
	c.Function.Name = name
	c.Function.Arguments = json.RawMessage(args)
	return Message{Role: "assistant", ToolCalls: []ToolCall{c}}
}

// fakeTools stands in for the games, discord and fitness APIs, routed by
// Host like the real server, and records every request that changes
// something.
type fakeTools struct {
	mu      sync.Mutex
	changes []string
}

func (f *fakeTools) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	key := strings.TrimSuffix(r.Host, ".internal") + " " + r.Method + " " + r.URL.Path
	if r.Method != http.MethodGet {
		f.mu.Lock()
		f.changes = append(f.changes, key)
		f.mu.Unlock()
	}
	switch key {
	case "games GET /api/servers":
		io.WriteString(w, `[{"id":"valheim","name":"Viking Night","game":"valheim","state":{"running":true,"started_at":"2026-12-01T20:00:00Z"},"players":{"online":2,"max":10,"names":["Ann","Bo"]}},
			{"id":"mc","name":"Survival","game":"minecraft","whitelist":true,"state":{"running":false}}]`)
	case "games POST /api/servers/valheim/restart", "games PUT /api/servers/mc/whitelist/Steve":
		io.WriteString(w, `{}`)
	default:
		w.WriteHeader(http.StatusNotFound)
		io.WriteString(w, `{"error":"not here"}`)
	}
}

func setup(t *testing.T, replies ...Message) (*Chat, *fakeModel, *fakeTools) {
	t.Helper()
	tools := &fakeTools{}
	srv := httptest.NewServer(tools)
	t.Cleanup(srv.Close)
	model := &fakeModel{replies: replies}
	c := New(model, NewInternal(srv.URL), slog.New(slog.DiscardHandler))
	c.now = func() time.Time { return time.Date(2026, 12, 1, 23, 0, 0, 0, time.UTC) }
	return c, model, tools
}

var ann = users.User{ID: "ann", Name: "Ann", Color: "green", Units: users.UnitsMetric}

func reply(t *testing.T, c *Chat, text string) []Event {
	t.Helper()
	var events []Event
	err := c.Reply(context.Background(), ann, []Message{{Role: "user", Content: text}}, func(e Event) { events = append(events, e) })
	if err != nil {
		t.Fatal(err)
	}
	return events
}

func TestReadToolFeedsTheModel(t *testing.T) {
	c, model, tools := setup(t, call("game_servers", `{}`), Message{Role: "assistant", Content: "Ann and Bo are on Viking Night."})
	events := reply(t, c, "who's online?")
	if len(model.seen) != 2 {
		t.Fatalf("model called %d times, want 2", len(model.seen))
	}
	last := model.seen[1][len(model.seen[1])-1]
	if last.Role != "tool" || !strings.Contains(last.Content, "2 of 10 online: Ann, Bo") || !strings.Contains(last.Content, "Survival (minecraft): stopped") {
		t.Errorf("tool answer = %+v", last)
	}
	if events[0].Type != "tool" || events[len(events)-1].Type != "token" {
		t.Errorf("events = %+v", events)
	}
	if len(tools.changes) != 0 {
		t.Errorf("a read changed something: %v", tools.changes)
	}
}

func TestChangeWaitsForConfirm(t *testing.T) {
	c, model, tools := setup(t, call("manage_game_server", `{"server":"valheim","action":"restart"}`))
	events := reply(t, c, "restart valheim")
	if len(model.seen) != 1 {
		t.Errorf("model called %d times; a card should end the reply", len(model.seen))
	}
	var card ActionView
	for _, e := range events {
		if e.Type == "action" {
			card = e.Data.(ActionView)
		}
	}
	if card.Title != "Restart Viking Night" || card.State != Pending || !strings.Contains(card.Warning, "2 people") {
		t.Fatalf("card = %+v", card)
	}
	if len(tools.changes) != 0 {
		t.Fatalf("changed before Confirm: %v", tools.changes)
	}

	done, err := c.actions.Confirm(context.Background(), card.ID, c.now())
	if err != nil || done.State != Done || done.Result != "Restarted Viking Night." {
		t.Fatalf("confirm = %+v, %v", done, err)
	}
	if _, err := c.actions.Confirm(context.Background(), card.ID, c.now()); !errors.Is(err, ErrUsed) {
		t.Errorf("second confirm: %v, want ErrUsed", err)
	}
	if fmt.Sprint(tools.changes) != "[games POST /api/servers/valheim/restart]" {
		t.Errorf("changes = %v, want exactly one restart", tools.changes)
	}
}

func TestBadArgumentsGoBackToTheModel(t *testing.T) {
	tests := []struct{ name, args, want string }{
		{"made-up server", `{"server":"terraria","action":"restart"}`, "the servers are Viking Night or Survival"},
		{"stopped server", `{"server":"Survival","action":"stop"}`, "isn't running"},
		{"unknown field", `{"server":"mc","action":"start","force":true}`, "unknown field"},
		{"bad action", `{"server":"mc","action":"delete"}`, "start, stop or restart"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, model, _ := setup(t, call("manage_game_server", tt.args), Message{Role: "assistant", Content: "Sorry."})
			for _, e := range reply(t, c, "do it") {
				if e.Type == "action" {
					t.Fatalf("got a card: %+v", e.Data)
				}
			}
			if got := model.seen[1][len(model.seen[1])-1].Content; !strings.Contains(got, tt.want) {
				t.Errorf("model was told %q, want it to contain %q", got, tt.want)
			}
		})
	}
}

func TestCancelAndExpiry(t *testing.T) {
	c, _, tools := setup(t,
		call("minecraft_whitelist", `{"server":"Survival","player":"Steve","action":"add"}`),
		call("minecraft_whitelist", `{"server":"Survival","player":"Steve","action":"add"}`))
	first := reply(t, c, "add Steve")[1].Data.(ActionView)
	if _, err := c.actions.Cancel(first.ID, c.now()); err != nil {
		t.Fatal(err)
	}
	if _, err := c.actions.Confirm(context.Background(), first.ID, c.now()); !errors.Is(err, ErrUsed) {
		t.Errorf("confirm after cancel: %v", err)
	}
	second := reply(t, c, "add Steve")[1].Data.(ActionView)
	if _, err := c.actions.Confirm(context.Background(), second.ID, c.now().Add(actionTTL+time.Second)); !errors.Is(err, ErrNoAction) {
		t.Errorf("confirm after expiry: %v", err)
	}
	if len(tools.changes) != 0 {
		t.Errorf("changes = %v", tools.changes)
	}
}

func TestOllamaStreams(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Model   string         `json:"model"`
			Stream  bool           `json:"stream"`
			Options map[string]any `json:"options"`
		}
		json.NewDecoder(r.Body).Decode(&req)
		if req.Model != "m" || !req.Stream || req.Options["temperature"] != 0.1 {
			t.Errorf("request = %+v", req)
		}
		io.WriteString(w, `{"message":{"role":"assistant","content":"Hel"},"done":false}
{"message":{"role":"assistant","content":"lo","tool_calls":[{"function":{"name":"game_servers","arguments":{}}}]},"done":false}
{"message":{"role":"assistant","content":""},"done":true}
`)
	}))
	defer srv.Close()
	var got strings.Builder
	msg, err := NewOllama(srv.URL, "m").Chat(context.Background(), nil, nil, func(s string) { got.WriteString(s) })
	if err != nil {
		t.Fatal(err)
	}
	if got.String() != "Hello" || msg.Content != "Hello" || len(msg.ToolCalls) != 1 || msg.ToolCalls[0].Function.Name != "game_servers" {
		t.Errorf("got %q, %+v", got.String(), msg)
	}
}
