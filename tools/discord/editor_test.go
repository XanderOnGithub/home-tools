package discord

import (
	"bytes"
	"image/gif"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/bwmarrin/discordgo"
)

func TestBareEditors(t *testing.T) {
	b, _ := newTestBot(t)
	cfg := b.store.Config()
	cfg.Features.Blob.Enabled = true
	if _, err := b.store.SaveConfig(cfg); err != nil {
		t.Fatal(err)
	}
	for _, cmd := range commands(cfg.Features) {
		if cmd.Name != "blob" && cmd.Name != "sens" {
			continue
		}
		for _, option := range cmd.Options {
			if option.Required {
				t.Fatal(option.Name)
			}
		}
		r := run(b, invocation{command: cmd.Name, userID: alice, userName: "Jim"})
		if !r.deferred || !r.private || len(r.edited) != 1 {
			t.Fatal(r)
		}
		rep := r.edited[0]
		if cmd.Name == "blob" {
			if rep.file == nil || rep.title != "Jim" {
				t.Fatal(rep.title)
			}
			continue
		}
		if len(rep.rows) != 4 || !rep.rows[3].Components[0].(discordgo.Button).Disabled {
			t.Fatal(rep)
		}
		for _, row := range rep.rows[:2] {
			menu := row.Components[0].(discordgo.SelectMenu)
			if len(menu.Options) != 17 {
				t.Fatal(menu)
			}
			for _, o := range menu.Options {
				if o.Emoji == nil || o.Emoji.Name == "" {
					t.Fatal(o)
				}
			}
		}
	}
}

func TestEditorSettings(t *testing.T) {
	b, _ := newTestBot(t)
	d := draft{kind: "sens"}
	for action, value := range map[string]string{"from": "overwatch2", "to": "valorant"} {
		if problem := d.change(action, []string{value}, nil); problem != "" {
			t.Fatal(problem)
		}
	}
	for _, v := range []string{"0", "NaN", "Inf", "-1", "1e500", ""} {
		if d.change("apply", nil, map[string]string{"value": v}) == "" {
			t.Fatal(v)
		}
	}
	if d.change("apply", nil, map[string]string{"value": "5", "target": "1600"}) == "" {
		t.Fatal("missing current DPI")
	}
	if issue := d.change("apply", nil, map[string]string{"value": "5", "dpi": "800", "target": "1600"}); issue != "" {
		t.Fatal(issue)
	}
	if result := b.result(d); !strings.Contains(result.content, "0.236") || !strings.Contains(result.detail, "34.6 cm") || len(result.rows) != 0 {
		t.Fatal(result)
	}
	if d.change("swap", nil, nil) != "" || d.from != "valorant" || d.to != "overwatch2" {
		t.Fatal(d)
	}
	d = draft{kind: "blob"}
	for _, hex := range []string{"-1", "16777216", "null", ""} {
		if d.change("apply", nil, map[string]string{"name": "Jim", "color": hex}) == "" {
			t.Fatal(hex)
		}
	}
	if d.change("apply", nil, map[string]string{"name": "Jim", "color": "0"}) != "" {
		t.Fatal("black rejected")
	}
	if d.change("animate", nil, nil) != "" || !d.animated {
		t.Fatal("toggle")
	}
	image, err := gif.DecodeAll(bytes.NewReader(b.result(d).file.data))
	if err != nil || len(image.Image) < 2 {
		t.Fatal(err)
	}
	if r, g, b, _ := image.Image[0].Palette[1].RGBA(); r+g+b != 0 {
		t.Fatal("wrong palette")
	}
	if d.change("random", nil, nil) != "" || d.name == "Jim" || d.hex > 0xffffff {
		t.Fatal(d)
	}
}

func TestEditorWire(t *testing.T) {
	b, _ := newTestBot(t)
	cfg := b.store.Config()
	cfg.Features.Blob.Enabled = true
	if _, err := b.store.SaveConfig(cfg); err != nil {
		t.Fatal(err)
	}
	s, err := discordgo.New("")
	if err != nil {
		t.Fatal(err)
	}
	var requests []string
	s.Client.Transport = capture(func(req *http.Request) (*http.Response, error) {
		var body string
		if strings.HasPrefix(req.Header.Get("Content-Type"), "multipart/") {
			if err := req.ParseMultipartForm(1 << 20); err != nil {
				t.Fatal(err)
			}
			body = req.FormValue("payload_json")
		} else {
			raw, err := io.ReadAll(req.Body)
			if err != nil {
				t.Fatal(err)
			}
			body = string(raw)
		}
		requests = append(requests, req.Method+" "+body)
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader("{}"))}, nil
	})
	r := &interactionResponder{s: s, i: &discordgo.Interaction{ID: "1", Token: "fake", AppID: "2"}}
	d := draft{kind: "blob", owner: alice, id: "draft", expires: b.now().Add(time.Minute), name: "Jim", hex: 0x112233}
	b.editors.put(d, b.now())
	click := func(user string, d draft, action string) {
		t.Helper()
		if err := b.act(r, user, d.control(action), nil, nil); err != nil {
			t.Fatal(err)
		}
	}
	click(bob, d, "share")
	if !strings.Contains(requests[0], `"flags":32832`) {
		t.Fatal(requests)
	}
	click(alice, d, "settings")
	if !strings.Contains(requests[1], `"type":28`) || !strings.Contains(requests[1], `"default":1122867`) {
		t.Fatal(requests)
	}
	e := &discordgo.Event{Type: "INTERACTION_CREATE", RawData: []byte(`{"type":5,"application_id":"2","id":"3","token":"fake","member":{"user":{"id":"` + alice + `"}},"data":{"custom_id":"edit:draft:apply","components":[{"type":18,"component":{"type":4,"custom_id":"name","value":"Mint"}},{"type":18,"component":{"type":28,"custom_id":"color","value":0}}]}}`)}
	b.onEditorModal(s, e)
	if len(requests) != 4 || !strings.Contains(requests[3], "mint.png") || !strings.Contains(requests[3], `"attachments":[{`) || !strings.Contains(requests[3], "#000000") {
		t.Fatal(requests)
	}
	click(alice, d, "share")
	if !strings.Contains(requests[4], "out of date") {
		t.Fatal(requests)
	}
	for _, next := range b.editors.active {
		d = next
	}
	click(alice, d, "share")
	if len(requests) != 8 || !strings.Contains(requests[6], `"flags":32768`) || strings.Contains(requests[6], "custom_id") || !strings.Contains(requests[7], `"attachments":[]`) {
		t.Fatal(requests)
	}
	click(alice, d, "share")
	if len(requests) != 9 || !strings.Contains(requests[8], "out of date") {
		t.Fatal(requests)
	}
	b.editors.put(d, b.now())
	click(alice, d, "cancel")
	if len(b.editors.active) != 0 || !strings.Contains(requests[10], "discarded") {
		t.Fatal(requests)
	}
	b.editors.put(d, b.now())
	if _, ok := b.editors.take(d.id, alice, d.expires); ok {
		t.Fatal("expired")
	}
}

func TestCustomBlobAPI(t *testing.T) {
	for _, hex := range []string{"96a578", "xyzxyz", "12345"} {
		w := httptest.NewRecorder()
		(&handlers{}).getBlob(w, httptest.NewRequest("GET", "/api/blob?name=Jim&color=%23"+hex, nil))
		if hex != "96a578" {
			if w.Code != 400 {
				t.Fatal(w.Code)
			}
			continue
		}
		img, err := png.Decode(w.Body)
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for y := range 512 {
			for x := range 512 {
				r, g, b, a := img.At(x, y).RGBA()
				if r == 0x9696 && g == 0xa5a5 && b == 0x7878 && a == 65535 {
					found = true
					break
				}
			}
		}
		if !found {
			t.Fatal("missing requested color")
		}
	}
}

func TestDraftClaim(t *testing.T) {
	var store editorStore
	now := time.Now()
	store.put(draft{id: "one", owner: alice, expires: now.Add(time.Minute)}, now)
	results := make(chan bool, 2)
	for range 2 {
		go func() { _, ok := store.take("one", alice, now); results <- ok }()
	}
	if <-results == <-results {
		t.Fatal("expected exactly one claim")
	}
}
