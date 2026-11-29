package games

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	vikingID = "76561198000000001"
	otherID  = "76561198000000002"
)

// fakeSteam answers profile pages like steamcommunity.com's ?xml=1, and
// serves the avatar itself.
func fakeSteam(t *testing.T) {
	t.Helper()
	var srv *httptest.Server
	srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/profiles/" + vikingID, "/id/ragnar":
			fmt.Fprintf(w, `<?xml version="1.0"?><profile><steamID64>%s</steamID64><steamID><![CDATA[Ragnar]]></steamID><avatarMedium><![CDATA[%s/pic.jpg]]></avatarMedium></profile>`, vikingID, srv.URL)
		case "/pic.jpg":
			w.Write([]byte("\xff\xd8\xff\xe0fakejpeg"))
		default:
			fmt.Fprint(w, `<?xml version="1.0"?><response><error><![CDATA[The specified profile could not be found.]]></error></response>`)
		}
	}))
	t.Cleanup(srv.Close)
	old := steamClient
	steamClient = func() *steam {
		return &steam{client: srv.Client(), base: srv.URL + "/", picOK: func(string) bool { return true }}
	}
	t.Cleanup(func() { steamClient = old })
}

func TestValheimLists(t *testing.T) {
	fakeSteam(t)
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "worlds_local"), 0o755)
	os.MkdirAll(filepath.Join(dir, "backups"), 0o755)
	os.WriteFile(filepath.Join(dir, "adminlist.txt"), []byte("// List admin players ID  ONE per line\n"+otherID+"\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "worlds_local", "Midgard.db"), make([]byte, 100), 0o644)
	os.WriteFile(filepath.Join(dir, "worlds_local", "Midgard.fwl"), make([]byte, 10), 0o644)
	os.WriteFile(filepath.Join(dir, "worlds_local", "Midgard.db.old"), make([]byte, 90), 0o644)
	os.WriteFile(filepath.Join(dir, "backups", "worlds-20261129-120000.zip"), []byte("zip"), 0o644)

	h, data := contentHandlers(t, nil, Server{ID: "vh", Name: "Vikings", Game: GameValheim, Container: "vh", Files: dir})

	rec := req(h, "GET", "/api/servers/vh/valheim", "")
	if rec.Code != 200 {
		t.Fatalf("GET = %d %s", rec.Code, rec.Body)
	}
	var v valheimView
	json.Unmarshal(rec.Body.Bytes(), &v)
	if !v.Files || !v.Writable || len(v.Lists["admins"]) != 1 || v.Lists["admins"][0].ID != otherID || len(v.Lists["banned"]) != 0 {
		t.Errorf("view = %+v", v)
	}
	if len(v.Worlds) != 1 || v.Worlds[0].Name != "Midgard" || v.Worlds[0].Size != 200 {
		t.Errorf("worlds = %+v", v.Worlds)
	}
	if len(v.Backups) != 1 {
		t.Errorf("backups = %+v", v.Backups)
	}

	// Add to the admin list: the old file is backed up, the new one keeps its lines.
	rec = req(h, "PUT", "/api/servers/vh/valheim/lists/admins/"+vikingID, "")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "Added Ragnar to the admin list") {
		t.Fatalf("PUT = %d %s", rec.Code, rec.Body)
	}
	got, _ := os.ReadFile(filepath.Join(dir, "adminlist.txt"))
	if want := "// List admin players ID  ONE per line\n" + otherID + "\n" + vikingID + "\n"; string(got) != want {
		t.Errorf("adminlist = %q", got)
	}
	if ms, _ := filepath.Glob(filepath.Join(data, "backups", "vh", "*", "files", "adminlist.txt")); len(ms) != 1 {
		t.Errorf("backups of adminlist = %v", ms)
	}

	// A new ban list gets Valheim's header; adding twice changes nothing.
	req(h, "PUT", "/api/servers/vh/valheim/lists/banned/"+otherID, "")
	rec = req(h, "PUT", "/api/servers/vh/valheim/lists/banned/"+otherID, "")
	if rec.Code != 200 {
		t.Fatalf("second PUT = %d", rec.Code)
	}
	got, _ = os.ReadFile(filepath.Join(dir, "bannedlist.txt"))
	if string(got) != "// List banned players ID  ONE per line\n"+otherID+"\n" {
		t.Errorf("bannedlist = %q", got)
	}

	// Remove, then Undo through the change history.
	req(h, "DELETE", "/api/servers/vh/valheim/lists/admins/"+otherID, "")
	got, _ = os.ReadFile(filepath.Join(dir, "adminlist.txt"))
	if strings.Contains(string(got), otherID) {
		t.Errorf("not removed: %q", got)
	}
	var history []backupManifest
	json.Unmarshal(req(h, "GET", "/api/servers/vh/backups", "").Body.Bytes(), &history)
	if len(history) != 3 {
		t.Fatalf("history = %+v", history)
	}
	if rec := req(h, "POST", "/api/servers/vh/backups/"+history[0].ID+"/restore", ""); rec.Code != 200 {
		t.Fatalf("undo = %d %s", rec.Code, rec.Body)
	}
	got, _ = os.ReadFile(filepath.Join(dir, "adminlist.txt"))
	if !strings.Contains(string(got), otherID) {
		t.Errorf("undo didn't put it back: %q", got)
	}

	// The bot's whitelist route uses the permitted list in the same folder.
	if rec := req(h, "PUT", "/api/servers/vh/whitelist/"+vikingID, ""); rec.Code != 200 {
		t.Fatalf("whitelist PUT = %d %s", rec.Code, rec.Body)
	}
	if _, err := os.Stat(filepath.Join(dir, "permittedlist.txt")); err != nil {
		t.Error("permittedlist.txt not written in the config folder")
	}

	// Refusals.
	for _, c := range []struct {
		method, path string
		code         int
	}{
		{"PUT", "/api/servers/vh/valheim/lists/admins/12345", 400},
		{"PUT", "/api/servers/vh/valheim/lists/owners/" + vikingID, 404},
		{"GET", "/api/servers/vh/valheim/backups/..%2Fadminlist.txt", 404},
		{"GET", "/api/servers/vh/valheim/backups/nope.zip", 404},
	} {
		if rec := req(h, c.method, c.path, ""); rec.Code != c.code {
			t.Errorf("%s %s = %d, want %d", c.method, c.path, rec.Code, c.code)
		}
	}
	if rec := req(h, "GET", "/api/servers/vh/valheim/backups/worlds-20261129-120000.zip", ""); rec.Code != 200 || rec.Body.String() != "zip" {
		t.Errorf("download = %d %q", rec.Code, rec.Body)
	}
}

func TestSteamResolve(t *testing.T) {
	fakeSteam(t)
	h, _ := contentHandlers(t, nil)
	for q, want := range map[string]int{
		vikingID: 200,
		"https://steamcommunity.com/profiles/" + vikingID + "/": 200,
		"https://steamcommunity.com/id/ragnar":                  200,
		"ragnar":                                                200,
		"nobody-here":                                           404,
		"https://evil.example/profiles/" + vikingID:             400,
		"not a name!":                                           400,
	} {
		rec := req(h, "GET", "/api/steam/resolve?q="+strings.ReplaceAll(q, " ", "+"), "")
		if rec.Code != want {
			t.Errorf("resolve %q = %d %s, want %d", q, rec.Code, rec.Body, want)
			continue
		}
		if want == 200 && !strings.Contains(rec.Body.String(), `"name":"Ragnar"`) {
			t.Errorf("resolve %q = %s", q, rec.Body)
		}
	}
	if rec := req(h, "GET", "/api/steam/"+vikingID+"/avatar", ""); rec.Code != 200 || rec.Header().Get("Content-Type") != "image/jpeg" {
		t.Errorf("avatar = %d %s", rec.Code, rec.Header())
	}
	if rec := req(h, "GET", "/api/steam/"+otherID+"/avatar", ""); rec.Code != 404 {
		t.Errorf("unknown avatar = %d", rec.Code)
	}
}
