package discord

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bwmarrin/discordgo"
)

// Explicitly opt in. The ordinary suite is deterministic and stays offline.
func TestLiveServiceFeeds(t *testing.T) {
	if os.Getenv("CHECK_GAME_FEEDS") != "1" {
		t.Skip("set CHECK_GAME_FEEDS=1 to contact providers")
	}
	var m serviceMonitor
	for _, p := range providers {
		for _, eu := range []bool{false, true} {
			if eu && p.eu == "" {
				continue
			}
			t.Run(p.id+"-"+p.scope(eu), func(t *testing.T) {
				t.Parallel()
				r := m.check(t.Context(), p, eu)
				if r.state == unknown {
					t.Error("unavailable or schema changed")
				}
				t.Log(r.label())
			})
		}
	}
}

func TestServiceFeeds(t *testing.T) {
	now := time.Unix(2000000000, 0)
	tests := []struct {
		id, body string
		want     health
	}{
		{"league", `{"id":"NA1","incidents":[],"maintenances":[]}`, clearFeed},
		{"league", `{"id":"EUW1","incidents":[],"maintenances":[]}`, unknown},
		{"valorant", `{"id":"NA","incidents":[{"titles":[{"locale":"en_US","content":"Login"}]}],"maintenances":[]}`, alert},
		{"riot", `{"id":"KeystoneFoundationLive","incidents":[],"maintenances":[{"maintenance_status":"scheduled"}]}`, clearFeed},
		{"xbox", `<ServiceStatus><Status><Overall><State>Limited</State></Overall></Status><CoreServices><Category><Name>Sign-in</Name><Status><Name>Limited</Name></Status></Category></CoreServices></ServiceStatus>`, alert},
		{"psn", `{"countries":[{"countryCode":"US","status":[],"services":[{"serviceName":"Play","status":[{}]}]}]}`, alert},
		{"epic", `{"status":{"indicator":"none"},"components":[{"name":"Login","status":"partial_outage"}]}`, alert},
		{"tarkov", `[{"name":"Matchmaking","status":0}]`, clearFeed},
		{"tarkov", `[{"name":"Matchmaking"}]`, unknown},
		{"nintendo", `{"operational_statuses":[],"temporary_maintenances":[{"event_status":"3"}]}`, clearFeed},
		{"nintendo", `{"operational_statuses":[{"event_status":"1"}],"temporary_maintenances":[]}`, alert},
		{"steam", `{"response":{"success":true,"serverlist":[{"endpoint":"example"}]}}`, signalOnly},
		{"minecraft", `{"id":"069a79f444e94726a5befca90e38aaf5"}`, signalOnly},
		{"blizzard", `{"issuer":"https://oauth.battle.net"}`, signalOnly},
		{"deadlock", `[{"match_id":12,"start_time":1999999900}]`, signalOnly},
		{"deadlock", `[{"match_id":12,"start_time":1999900000}]`, unknown},
		{"cs2", `{"response":{"result":1,"player_count":45000}}`, signalOnly},
		{"poe2", `{"response":{"result":42}}`, unknown},
		{"overwatch", `{"response":{"result":1,"player_count":0}}`, unknown},
	}
	for _, tt := range tests {
		if got := decodeReport(tt.id, false, []byte(tt.body), now); got.state != tt.want {
			t.Errorf("%s: %+v", tt.id, got)
		}
	}
	for _, p := range providers {
		for _, bad := range []string{"", "{}", "null", "<html>error</html>"} {
			if decodeReport(p.id, false, []byte(bad), now).state != unknown {
				t.Errorf("%s accepted %q", p.id, bad)
			}
		}
	}
}

func TestStatusCommandAndCache(t *testing.T) {
	b, _ := newTestBot(t)
	var calls atomic.Int32
	b.monitor.client = &http.Client{Transport: capture(func(r *http.Request) (*http.Response, error) {
		calls.Add(1)
		if r.URL.Host != "lol.secure.dyn.riotcdn.net" {
			t.Errorf("unexpected URL %s", r.URL)
		}
		body := `{"id":"NA1","incidents":[],"maintenances":[]}`
		if strings.HasSuffix(r.URL.Path, "euw1.json") {
			body = `{"id":"EUW1","incidents":[{"titles":[{"locale":"en_US","content":"Login"}]}],"maintenances":[]}`
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	r := &fakeResponder{}
	in := invocation{command: "status", userID: bob, opts: map[string]any{"game": "league"}}
	if err := b.community(&discordgo.Interaction{ChannelID: channel}, in, r); err != nil || !r.private || !r.deferred || !strings.Contains(r.last(), "No issues") {
		t.Fatal(err, r)
	}
	var d draft
	for _, v := range b.editors.active {
		d = v
	}
	if d.changeService("watch", nil) == "" || d.changeService("service", []string{"http://localhost"}) == "" {
		t.Fatal("invalid control accepted")
	}
	if err := d.changeService("region", nil); err != "" {
		t.Fatal(err)
	}
	b.loadServices(&d)
	if !strings.Contains(b.result(d).content, "Login") || len(b.result(d).rows) != 0 {
		t.Fatal(d)
	}
	var wg sync.WaitGroup
	for range 12 {
		wg.Go(func() { copy := d; b.loadServices(&copy) })
	}
	wg.Wait()
	if calls.Load() != 2 {
		t.Fatal(calls.Load())
	}
	view := b.preview(d)
	raw, _ := json.Marshal(view.message())
	if !strings.Contains(string(raw), "DM when clear") {
		t.Fatal(string(raw))
	}
	if len(serviceCommand(nil).Options[0].Choices) != 15 {
		t.Fatal("catalog")
	}
}

func TestRecoveryWatch(t *testing.T) {
	var m serviceMonitor
	now := time.Now()
	key := serviceKey{"league", false}
	sub := subscription{key, alice}
	m.watch(sub, "watch", now)
	m.watch(sub, "watch", now)
	if len(m.pending(now)) != 1 {
		t.Fatal("dedup")
	}
	for _, state := range []health{unknown, signalOnly, alert} {
		if len(m.resolved(key, report{state: state}, now)) != 0 {
			t.Fatal("false recovery")
		}
	}
	for _, want := range []int{1, 0} {
		if got := m.resolved(key, report{state: clearFeed}, now); len(got) != want {
			t.Fatal(got)
		}
	}
	m.watch(sub, "watch", now)
	if m.watch(sub, "unwatch", now) {
		t.Fatal("still enabled")
	}
	m.watch(sub, "watch", now)
	if len(m.pending(now.Add(6*time.Hour))) != 0 {
		t.Fatal("expired")
	}
}

func TestFailedFeedDoesNotReuseGoodStatus(t *testing.T) {
	p, _ := lookupProvider("epic")
	var m serviceMonitor
	m.client = &http.Client{Transport: capture(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 503, Body: io.NopCloser(strings.NewReader("unavailable"))}, nil
	})}
	m.rows.Store(p.key(false), &cachedReport{value: report{state: clearFeed, at: time.Now().Add(-2 * time.Minute)}})
	if m.check(context.Background(), p, false).state != unknown {
		t.Fatal("stale")
	}
}
