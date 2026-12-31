package discord

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/bwmarrin/discordgo"
)

// Exercise the real DiscordGo request path without a token or a network.
type capture func(*http.Request) (*http.Response, error)

func (f capture) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestCardWire(t *testing.T) {
	b, _ := newTestBot(t)
	s, err := discordgo.New("")
	if err != nil {
		t.Fatal(err)
	}
	b.sess = s
	var requests []map[string]any
	var methods []string
	s.Client.Transport = capture(func(r *http.Request) (*http.Response, error) {
		var v map[string]any
		if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/") {
			if err := r.ParseMultipartForm(1 << 20); err != nil {
				t.Fatal(err)
			}
			if len(r.MultipartForm.File["files[0]"]) != 1 {
				t.Fatal("missing attachment")
			}
			if err := json.Unmarshal([]byte(r.FormValue("payload_json")), &v); err != nil {
				t.Fatal(err)
			}
		} else if err := json.NewDecoder(r.Body).Decode(&v); err != nil {
			t.Fatal(err)
		}
		requests = append(requests, v)
		methods = append(methods, r.Method)
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"id":"123456789012345678","components":[{"type":24}]}`))}, nil
	})
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	r := interactionResponder{s: s, i: &discordgo.Interaction{ID: "1", Token: "fake", AppID: "2"}}
	check(r.send(reply{content: "Private", private: true}))
	check(r.later(true))
	players := strings.Fields(strings.Repeat("Steve ", 21))
	list := whitelistCard("Test", players)
	if list.file == nil || string(list.file.data) != strings.Join(players, "\n") {
		t.Fatal("incomplete export")
	}
	check(r.edit(list))
	check(r.send(b.drawBlob("Jim", colorHex[ColorBlue], false)))
	board := StatusBoard{ServerID: "mc", ChannelID: channel}
	card := reply{title: "Minecraft", content: "Running", roster: "Steve"}
	check(b.putBoard(board, card))
	check(b.putBoard(board, card))
	if strings.Join(methods, ",") != "POST,POST,PATCH,POST,POST,PATCH" {
		t.Fatal(methods)
	}
	for i, v := range requests {
		if i == 0 || i == 1 || i == 3 {
			v = v["data"].(map[string]any)
		}
		if i == 1 {
			if v["flags"] != float64(64) {
				t.Fatalf("private defer: %v", v)
			}
			continue
		}
		want := 32768
		if i == 0 {
			want += 64
		}
		if _, ok := v["content"]; ok || v["flags"] != float64(want) {
			t.Fatalf("payload %d: %v", i, v)
		}
		if embeds, ok := v["embeds"]; ok != (i == 5) || ok && len(embeds.([]any)) != 0 {
			t.Fatalf("embed migration: %v", v)
		}
		mentions := v["allowed_mentions"].(map[string]any)
		if len(mentions["parse"].([]any)) != 0 {
			t.Fatal("mentions enabled")
		}
		root := v["components"].([]any)[0].(map[string]any)
		if root["type"] != float64(17) {
			t.Fatal(root)
		}
		data, _ := json.Marshal(root)
		for _, want := range map[int][]string{2: {`"type":13`, "attachment://whitelist.txt"}, 3: {`"type":12`, "attachment://jim.png"}, 4: {`"type":24`, `"label":"Playing now"`, "Steve"}}[i] {
			if !strings.Contains(string(data), want) {
				t.Fatalf("missing %s in %s", want, data)
			}
		}
	}
}

func TestSensSelect(t *testing.T) {
	b, _ := newTestBot(t)
	now := time.Unix(1800000000, 0)
	b.now = func() time.Time { return now }
	rep := run(b, invocation{command: "sens", userID: alice, opts: map[string]any{"from_game": "overwatch2", "to_game": "cs2", "value": 5.0, "from_dpi": int64(800), "to_dpi": int64(1600)}}).edited[0]
	m := rep.rows[1].Components[0].(discordgo.SelectMenu)
	if len(m.CustomID) > 100 || len(m.Options) != len(sensGames) || len(m.Options) > 25 {
		t.Fatal(m)
	}
	raw, err := json.Marshal(rep.message())
	if err != nil || !strings.Contains(string(raw), `"type":3`) {
		t.Fatal(string(raw), err)
	}
	var msg discordgo.Message
	if err := json.Unmarshal(raw, &msg); err != nil {
		t.Fatal(err)
	}
	pick := func(user string) reply {
		return b.compareSens(user, "sens:"+alice+":1800000900:overwatch2:5:800:1600", []string{"valorant"})
	}
	if v := pick(alice); !v.private || !strings.Contains(v.content, "0.236") || len(v.rows) > 0 {
		t.Fatal(v)
	}
	if v := pick(bob); !v.private || v.title != "" {
		t.Fatal(v)
	}
	now = now.Add(15 * time.Minute)
	if v := pick(alice); !v.private || v.title != "" {
		t.Fatal(v)
	}
}

func TestLookupCanLeaveQueue(t *testing.T) {
	b, _ := newTestBot(t)
	b.servers.gate <- struct{}{}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := b.gameServers(ctx, time.Second); err != context.Canceled {
		t.Fatal(err)
	}
}

type expiredResponder struct{ fakeResponder }

func (*expiredResponder) send(reply) error { return context.DeadlineExceeded }

func TestPowerAfterExpiredReply(t *testing.T) {
	b, g := newTestBot(t)
	in := invocation{command: "restart", userID: alice, opts: map[string]any{"server": "minecraft"}}
	if err := b.handle(context.Background(), in, &expiredResponder{}); err != context.DeadlineExceeded || len(g.restarts) != 0 {
		t.Fatal(err, g.restarts)
	}
	// The failed callback must not block a retry. Two simultaneous retries
	// must still result in just one actual restart.
	done := make(chan error, 2)
	for range 2 {
		go func() { done <- b.handle(context.Background(), in, &fakeResponder{}) }()
	}
	for range 2 {
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
	if len(g.restarts) != 1 {
		t.Fatal(g.restarts)
	}
}

func TestBoardLayoutBounds(t *testing.T) {
	long := strings.Repeat("🎮", 5000)
	card := reply{title: long, content: long, detail: long, roster: long}.card()
	count, units := 1, 0
	var walk func([]discordgo.MessageComponent)
	walk = func(children []discordgo.MessageComponent) {
		for _, part := range children {
			count++
			switch v := part.(type) {
			case discordgo.TextDisplay:
				for _, r := range v.Content {
					units++
					if r > 0xffff {
						units++
					}
				}
			case disclosure:
				walk(v.Components)
			}
		}
	}
	walk(card.Components)
	if count > 40 || units > 4000 {
		t.Fatal(count, units)
	}
	if hashCard(reply{roster: "Alex"}) == hashCard(reply{roster: "Steve"}) {
		t.Fatal("player change missed")
	}
}
