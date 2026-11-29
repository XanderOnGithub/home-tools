package games

import (
	"encoding/json"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// mcFolder writes a Minecraft server folder with made-up players.
func mcFolder(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{
		"server.properties":   "#Minecraft server properties\nmotd=Hi\nwhite-list=true\n",
		"whitelist.json":      `[{"uuid":"11111111-1111-1111-1111-111111111111","name":"bob"},{"uuid":"22222222-2222-2222-2222-222222222222","name":"Alice"}]`,
		"ops.json":            `[{"uuid":"22222222-2222-2222-2222-222222222222","name":"Alice","level":4,"bypassesPlayerLimit":false}]`,
		"banned-players.json": `[{"uuid":"33333333-3333-3333-3333-333333333333","name":"Griefer","created":"2026-11-29 18:00:00 -0500","source":"Alice","expires":"forever","reason":"Broke the farm"}]`,
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func mcHandlers(t *testing.T, servers ...Server) (http.Handler, *Store) {
	t.Helper()
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range servers {
		if err := store.SaveServer(s); err != nil {
			t.Fatal(err)
		}
	}
	mux := http.NewServeMux()
	Register(mux, store, nil, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	return mux, store
}

func TestMinecraftOverviewFromFiles(t *testing.T) {
	dir := mcFolder(t)
	before := snapshotDir(t, dir)
	addr, _ := fakeRCONReplies(t, "secret", map[string]string{
		"difficulty":                         "The difficulty is Normal",
		"time query daytime":                 "The time is 6000",
		"gamerule keepInventory":             "Gamerule keepInventory is currently set to: false",
		"gamerule keep_inventory":            "Gamerule keep_inventory is currently set to: true", // never asked: the first name answered
		"gamerule advance_time":              "Gamerule advance_time is currently set to: true",   // renamed rule: second name
		"gamerule playersSleepingPercentage": "Gamerule playersSleepingPercentage is currently set to: 100",
	})
	h, _ := mcHandlers(t, Server{ID: "mc", Name: "Paper", Game: GameMinecraft, Container: "mc", Query: addr, RCONPassword: "secret", Files: dir})

	rec := do(h, "GET", "/api/servers/mc/minecraft")
	if rec.Code != 200 {
		t.Fatalf("= %d %s", rec.Code, rec.Body)
	}
	var ov mcOverview
	if err := json.Unmarshal(rec.Body.Bytes(), &ov); err != nil {
		t.Fatal(err)
	}
	if !ov.Files || !ov.Live || ov.Whitelist == nil || ov.Whitelist.Enabled == nil || !*ov.Whitelist.Enabled {
		t.Fatalf("overview = %+v", ov)
	}
	names := func(l []mcPlayer) (out []string) {
		for _, p := range l {
			out = append(out, p.Name)
		}
		return out
	}
	if got := names(ov.Whitelist.Players); !slices.Equal(got, []string{"Alice", "bob"}) {
		t.Errorf("whitelist = %v (sorted, ignoring case)", got)
	}
	if len(ov.Ops) != 1 || ov.Ops[0].Level != 4 {
		t.Errorf("ops = %+v", ov.Ops)
	}
	if len(ov.Bans) != 1 || ov.Bans[0].Reason != "Broke the farm" || ov.Bans[0].By != "Alice" {
		t.Errorf("bans = %+v", ov.Bans)
	}
	w := ov.World
	if w == nil || w.Difficulty != "normal" || w.Time != 6000 {
		t.Fatalf("world = %+v", w)
	}
	wantRules := []mcRule{
		{Key: "keepInventory", Label: "Keep items when you die", Kind: "bool", Value: "false"},
		{Key: "advance_time", Label: "Day and night go by", Kind: "bool", Value: "true"},
		{Key: "playersSleepingPercentage", Label: "Sleeping players needed to skip the night (%)", Kind: "int", Value: "100"},
	}
	if !slices.Equal(w.Rules, wantRules) {
		t.Errorf("rules = %+v", w.Rules)
	}
	if after := snapshotDir(t, dir); !maps.Equal(before, after) {
		t.Error("reading the overview changed the server's files")
	}
}

func TestMinecraftOverviewWithoutFiles(t *testing.T) {
	addr, _ := fakeRCONReplies(t, "secret", map[string]string{
		"whitelist list": "There are 1 whitelisted player(s): bob",
		"difficulty":     "The difficulty is Hard",
	})
	h, _ := mcHandlers(t,
		Server{ID: "mc", Name: "Paper", Game: GameMinecraft, Container: "mc", Query: addr, RCONPassword: "secret"},
		Server{ID: "gone", Name: "Gone", Game: GameMinecraft, Container: "mc2", Files: "/nowhere/mc"},
	)
	rec := do(h, "GET", "/api/servers/mc/minecraft")
	body := rec.Body.String()
	for _, want := range []string{`"files":false`, `"live":true`, `"ops":null`, `"bans":null`, `"enabled":null`, `"name":"bob"`, `"difficulty":"hard"`, `"time":-1`, "Set files"} {
		if !strings.Contains(body, want) {
			t.Errorf("overview %s lacks %s", body, want)
		}
	}
	// Stopped (no RCON) and folder not mounted: still answers, says why.
	rec = do(h, "GET", "/api/servers/gone/minecraft")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "can't see /nowhere/mc") || !strings.Contains(rec.Body.String(), `"live":false`) {
		t.Errorf("= %d %s", rec.Code, rec.Body)
	}
}

func TestMinecraftActions(t *testing.T) {
	addr, cmds := fakeRCONReplies(t, "secret", map[string]string{
		"op Steve":                    "Made Steve a server operator",
		"ban Griefer Broke the farm":  "Banned Griefer: Broke the farm",
		"kick Steve":                  "Kicked Steve: Kicked by an operator",
		"gamemode creative Steve":     "Set Steve's game mode to Creative Mode",
		"whitelist on":                "Whitelist is now turned on",
		"gamerule keepInventory true": "Gamerule keepInventory is now set to: true",
		"time set night":              "Set the time to 13000",
	})
	h, store := mcHandlers(t,
		Server{ID: "mc", Name: "Paper", Game: GameMinecraft, Container: "mc", Query: addr, RCONPassword: "secret"},
		Server{ID: "vh", Name: "Valheim", Game: GameValheim, Container: "vh"},
	)
	tests := []struct {
		method, path, body string
		wantStatus         int
		wantBody           string
	}{
		{"POST", "/api/servers/mc/players/Steve", `{"action":"op"}`, 200, "operator"},
		{"POST", "/api/servers/mc/players/Griefer", `{"action":"ban","reason":" Broke the farm "}`, 200, "Banned"},
		{"POST", "/api/servers/mc/players/Steve", `{"action":"kick"}`, 200, "Kicked"},
		{"POST", "/api/servers/mc/players/Steve", `{"action":"gamemode","mode":"creative"}`, 200, "Creative"},
		{"POST", "/api/servers/mc/players/Steve", `{"action":"gamemode","mode":"god"}`, 400, "mode"},
		{"POST", "/api/servers/mc/players/Steve", `{"action":"stop"}`, 400, "unknown action"},
		{"POST", "/api/servers/mc/players/Steve", `{"action":"ban","reason":"a\nop Bad"}`, 400, "one line"},
		{"POST", "/api/servers/mc/players/St%20eve", `{"action":"op"}`, 400, "username"},
		{"POST", "/api/servers/mc/minecraft", `{"whitelist":true}`, 200, "turned on"},
		{"POST", "/api/servers/mc/minecraft", `{"rule":{"key":"keepInventory","value":"true"}}`, 200, "now set"},
		{"POST", "/api/servers/mc/minecraft", `{"rule":{"key":"keepInventory","value":"yes"}}`, 400, "true or false"},
		{"POST", "/api/servers/mc/minecraft", `{"rule":{"key":"commandBlockOutput","value":"true"}}`, 400, "not a rule"},
		{"POST", "/api/servers/mc/minecraft", `{"rule":{"key":"playersSleepingPercentage","value":"101"}}`, 400, "0 to 100"},
		{"POST", "/api/servers/mc/minecraft", `{"time":"night"}`, 200, "13000"},
		{"POST", "/api/servers/mc/minecraft", `{"time":"night","weather":"rain"}`, 400, "one thing"},
		{"POST", "/api/servers/mc/minecraft", `{"difficulty":"impossible"}`, 400, "difficulty"},
		{"POST", "/api/servers/vh/players/Steve", `{"action":"op"}`, 404, ""},
		{"PUT", "/api/servers/mc/name", `{"name":"  Summer   SMP "}`, 200, `"name":"Summer SMP"`},
		{"PUT", "/api/servers/mc/name", `{"name":"  "}`, 400, "1–40"},
		{"PUT", "/api/servers/mc/name", `{"name":"` + strings.Repeat("x", 41) + `"}`, 400, "1–40"},
	}
	for _, tt := range tests {
		t.Run(tt.method+" "+tt.path+" "+tt.body, func(t *testing.T) {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(tt.method, tt.path, strings.NewReader(tt.body)))
			if rec.Code != tt.wantStatus || !strings.Contains(rec.Body.String(), tt.wantBody) {
				t.Errorf("= %d %s, want %d containing %q", rec.Code, rec.Body, tt.wantStatus, tt.wantBody)
			}
		})
	}
	want := []string{"op Steve", "ban Griefer Broke the farm", "kick Steve", "gamemode creative Steve",
		"whitelist on", "gamerule keepInventory true", "time set night"}
	if got := cmds.all(); !slices.Equal(got, want) {
		t.Errorf("commands sent = %q, want %q", got, want)
	}
	// The nickname is Home Tools' own: the RCON settings are untouched.
	srv, _ := store.Server("mc")
	if srv.Name != "Summer SMP" || srv.Query != addr || srv.RCONPassword != "secret" {
		t.Errorf("after rename = %+v", srv)
	}
}

func TestServerFilesValidate(t *testing.T) {
	for _, s := range []Server{
		{ID: "a", Name: "A", Game: GameMinecraft, Container: "a", Files: "relative/path"},
		{ID: "a", Name: "A", Game: GameMinecraft, Container: "a", Files: "/data/../etc"},
		{ID: "a", Name: "A", Game: GameValheim, Container: "a", Files: "/valheim/"},
	} {
		if err := s.Validate(); err == nil {
			t.Errorf("%+v passed", s)
		}
	}
}

// snapshotDir reads every file in dir, to prove nothing was written.
func snapshotDir(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		out[e.Name()] = string(b)
	}
	return out
}
