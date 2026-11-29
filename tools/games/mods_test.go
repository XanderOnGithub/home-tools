package games

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func makeZip(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range files {
		f, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		f.Write([]byte(body))
	}
	zw.Close()
	return buf.Bytes()
}

// fakeThunderstore serves a tiny Valheim listing and its zips.
func fakeThunderstore(t *testing.T) {
	t.Helper()
	zips := map[string][]byte{
		"/dl/ValheimModding-Jotunn/2.20.0": makeZip(t, map[string]string{
			"manifest.json":      `{"name":"Jotunn","version_number":"2.20.0","dependencies":[]}`,
			"plugins/Jotunn.dll": "jotunn",
		}),
		"/dl/Azumatt-Sleepover/1.1.0": makeZip(t, map[string]string{
			"manifest.json":          `{"name":"Sleepover","version_number":"1.1.0","dependencies":["ValheimModding-Jotunn-2.20.0","denikson-BepInExPack_Valheim-5.4.2202"]}`,
			"Sleepover.dll":          "sleep v2",
			"config/Sleepover.cfg":   "default config",
			"BepInEx/patchers/p.dll": "patcher",
		}),
		"/dl/Bad-Slip/1.0.0": makeZip(t, map[string]string{"../../escape.txt": "nope"}),
	}
	var srv *httptest.Server
	srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/c/valheim/api/v1/package/" {
			pkg := func(owner, name, ver, desc string, deps string, dl int) string {
				return fmt.Sprintf(`{"full_name":"%s-%s","owner":"%s","name":"%s","package_url":"https://thunderstore.io/c/valheim/p/%s/%s/","date_updated":"2026-11-01T00:00:00Z","is_deprecated":false,"has_nsfw_content":false,"categories":["Mods","Server-side"],"versions":[{"description":"%s","icon":"%s/icon.png","version_number":"%s","dependencies":[%s],"download_url":"%s/dl/%s-%s/%s","downloads":%d,"is_active":true}]}`,
					owner, name, owner, name, owner, name, desc, srv.URL, ver, deps, srv.URL, owner, name, ver, dl)
			}
			fmt.Fprintf(w, "[%s,%s,%s,%s]",
				pkg("ValheimModding", "Jotunn", "2.20.0", "The Valheim library", "", 900),
				pkg("Azumatt", "Sleepover", "1.1.0", "Sleep anywhere", `"ValheimModding-Jotunn-2.20.0","denikson-BepInExPack_Valheim-5.4.2202"`, 500),
				pkg("denikson", "BepInExPack_Valheim", "5.4.2202", "BepInEx", "", 99999),
				pkg("Bad", "Slip", "1.0.0", "zip slip", "", 1),
			)
			return
		}
		if z, ok := zips[r.URL.Path]; ok {
			w.Write(z)
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(srv.Close)
	old := thunderstoreClient
	thunderstoreClient = func() *Thunderstore {
		ts := NewThunderstore()
		ts.base = srv.URL + "/"
		ts.client = srv.Client()
		ts.hostOK = func(string) bool { return true }
		return ts
	}
	t.Cleanup(func() { thunderstoreClient = old })
}

func TestValheimMods(t *testing.T) {
	fakeSteam(t)
	fakeThunderstore(t)
	dir := t.TempDir()
	plugins := filepath.Join(dir, "bepinex", "plugins")
	os.MkdirAll(filepath.Join(plugins, "Azumatt-Sleepover"), 0o755)
	os.WriteFile(filepath.Join(plugins, "Azumatt-Sleepover", "manifest.json"), []byte(`{"name":"Sleepover","version_number":"1.0.0"}`), 0o644)
	os.WriteFile(filepath.Join(plugins, "Azumatt-Sleepover", "Sleepover.dll"), []byte("sleep v1"), 0o644)
	os.WriteFile(filepath.Join(plugins, "HandMade.dll"), []byte("mine"), 0o644)
	os.MkdirAll(filepath.Join(dir, "bepinex", "config"), 0o755)
	os.WriteFile(filepath.Join(dir, "bepinex", "config", "Sleepover.cfg"), []byte("my settings"), 0o644)

	h, _ := contentHandlers(t, nil, Server{ID: "vh", Name: "Vikings", Game: GameValheim, Container: "vh", Files: dir})

	var v modsView
	rec := req(h, "GET", "/api/servers/vh/mods", "")
	json.Unmarshal(rec.Body.Bytes(), &v)
	if rec.Code != 200 || !v.Enabled || len(v.Items) != 2 || v.Items[0].Update != "1.1.0" || v.Items[1].FullName != "" {
		t.Fatalf("mods = %d %s", rec.Code, rec.Body)
	}

	rec = req(h, "GET", "/api/servers/vh/mods/search?q=sleep", "")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"installed":true`) || strings.Contains(rec.Body.String(), `"full_name":"denikson`) {
		t.Fatalf("search = %d %s", rec.Code, rec.Body)
	}
	rec = req(h, "GET", "/api/servers/vh/mods/search", "")
	if !strings.Contains(rec.Body.String(), `"total":3`) { // BepInEx left out
		t.Errorf("all = %s", rec.Body)
	}

	// Updating Sleepover brings Jotunn along, keeps my config, skips BepInEx.
	rec = req(h, "POST", "/api/servers/vh/mods", `{"package":"Azumatt-Sleepover"}`)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "Added Jotunn 2.20.0") || !strings.Contains(rec.Body.String(), "Updated Sleepover 1.1.0") {
		t.Fatalf("install = %d %s", rec.Code, rec.Body)
	}
	read := func(p ...string) string {
		b, _ := os.ReadFile(filepath.Join(append([]string{dir, "bepinex"}, p...)...))
		return string(b)
	}
	if read("plugins", "Azumatt-Sleepover", "Sleepover.dll") != "sleep v2" || read("plugins", "ValheimModding-Jotunn", "plugins", "Jotunn.dll") != "" && read("plugins", "ValheimModding-Jotunn", "Jotunn.dll") != "jotunn" {
		t.Errorf("files: %q %q", read("plugins", "Azumatt-Sleepover", "Sleepover.dll"), read("plugins", "ValheimModding-Jotunn", "Jotunn.dll"))
	}
	if read("config", "Sleepover.cfg") != "my settings" || read("patchers", "Azumatt-Sleepover", "p.dll") != "patcher" {
		t.Errorf("config %q patcher %q", read("config", "Sleepover.cfg"), read("patchers", "Azumatt-Sleepover", "p.dll"))
	}
	if _, err := os.Stat(filepath.Join(dir, "bepinex", "plugins", "denikson-BepInExPack_Valheim")); err == nil {
		t.Error("installed BepInEx itself")
	}

	// Undo puts version 1 back and takes Jotunn out again.
	var history []backupManifest
	json.Unmarshal(req(h, "GET", "/api/servers/vh/backups", "").Body.Bytes(), &history)
	if rec := req(h, "POST", "/api/servers/vh/backups/"+history[0].ID+"/restore", ""); rec.Code != 200 {
		t.Fatalf("undo = %d %s", rec.Code, rec.Body)
	}
	if read("plugins", "Azumatt-Sleepover", "Sleepover.dll") != "sleep v1" || read("plugins", "ValheimModding-Jotunn", "Jotunn.dll") != "" {
		t.Errorf("after undo: %q %q", read("plugins", "Azumatt-Sleepover", "Sleepover.dll"), read("plugins", "ValheimModding-Jotunn", "Jotunn.dll"))
	}

	if _, err := os.Stat(filepath.Join(dir, "bepinex", "plugins", "ValheimModding-Jotunn")); err == nil {
		t.Error("undo left Jotunn's empty folder")
	}

	// Remove a hand-made DLL; refuse paths and zip slips.
	if rec := req(h, "DELETE", "/api/servers/vh/mods", `{"file":"HandMade.dll"}`); rec.Code != 200 {
		t.Errorf("remove = %d %s", rec.Code, rec.Body)
	}
	for body, code := range map[string]int{
		`{"file":"../adminlist.txt"}`: 400,
		`{"file":"Nope-Missing"}`:     404,
	} {
		if rec := req(h, "DELETE", "/api/servers/vh/mods", body); rec.Code != code {
			t.Errorf("DELETE %s = %d, want %d", body, rec.Code, code)
		}
	}
	for body, code := range map[string]int{
		`{"package":"Bad-Slip"}`:                     502,
		`{"package":"../etc"}`:                       400,
		`{"package":"denikson-BepInExPack_Valheim"}`: 400,
		`{"package":"Nobody-Here"}`:                  400,
	} {
		if rec := req(h, "POST", "/api/servers/vh/mods", body); rec.Code != code {
			t.Errorf("POST %s = %d %s, want %d", body, rec.Code, rec.Body, code)
		}
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(dir), "escape.txt")); err == nil {
		t.Error("zip slip wrote outside")
	}
}
