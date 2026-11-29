package games

import (
	"crypto/sha1"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func sum1(b []byte) string   { s := sha1.Sum(b); return hex.EncodeToString(s[:]) }
func sum512(b []byte) string { s := sha512.Sum512(b); return hex.EncodeToString(s[:]) }

// fakeModrinth serves the API and the CDN from one TLS test server.
// Projects: "ess" (EssentialsX, needs "vault"), "vault", "bad" (file
// doesn't match its hash), "pack" (a resource pack).
func fakeModrinth(t *testing.T) (*Modrinth, map[string][]byte) {
	t.Helper()
	files := map[string][]byte{
		"EssentialsX-2.21.0.jar": []byte("ess new"),
		"EssentialsX-2.20.1.jar": []byte("ess old"),
		"Vault-1.7.3.jar":        []byte("vault"),
		"Bad-1.0.jar":            []byte("bad"),
		"Faithful-32x.zip":       []byte("pack"),
	}
	var srv *httptest.Server
	file := func(name string) map[string]any {
		h := map[string]string{"sha1": sum1(files[name]), "sha512": sum512(files[name])}
		if name == "Bad-1.0.jar" {
			h["sha512"] = sum512([]byte("something else"))
		}
		return map[string]any{"url": srv.URL + "/data/" + strings.Split(name, "-")[0] + "/versions/1/" + name, "filename": name, "primary": true, "size": len(files[name]), "hashes": h}
	}
	version := func(id, project, number, name, date string, deps ...string) map[string]any {
		d := []map[string]string{}
		for _, p := range deps {
			d = append(d, map[string]string{"project_id": p, "dependency_type": "required"})
		}
		return map[string]any{"id": id, "project_id": project, "version_number": number, "version_type": "release",
			"date_published": date, "loaders": []string{"paper"}, "game_versions": []string{"1.21.4"}, "files": []any{file(name)}, "dependencies": d}
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v2/project/{id}/version", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") != modrinthUA {
			t.Errorf("User-Agent = %q", r.Header.Get("User-Agent"))
		}
		var gv []string
		json.Unmarshal([]byte(r.URL.Query().Get("game_versions")), &gv)
		var out []any
		switch r.PathValue("id") {
		case "ess":
			out = []any{version("ess2", "ess", "2.21.0", "EssentialsX-2.21.0.jar", "2026-11-01T00:00:00Z", "vault"),
				version("ess1", "ess", "2.20.1", "EssentialsX-2.20.1.jar", "2026-06-01T00:00:00Z", "vault")}
		case "vault":
			out = []any{version("v1", "vault", "1.7.3", "Vault-1.7.3.jar", "2026-01-01T00:00:00Z")}
		case "bad":
			out = []any{version("b1", "bad", "1.0", "Bad-1.0.jar", "2026-01-01T00:00:00Z")}
		case "pack":
			out = []any{version("p1", "pack", "32x", "Faithful-32x.zip", "2026-01-01T00:00:00Z")}
		}
		if !slices.Equal(gv, []string{"1.21.4"}) {
			out = []any{}
		}
		json.NewEncoder(w).Encode(out)
	})
	byHash := func() map[string]any {
		return map[string]any{
			sum1(files["EssentialsX-2.20.1.jar"]): version("ess1", "ess", "2.20.1", "EssentialsX-2.20.1.jar", "2026-06-01T00:00:00Z"),
			sum1(files["EssentialsX-2.21.0.jar"]): version("ess2", "ess", "2.21.0", "EssentialsX-2.21.0.jar", "2026-11-01T00:00:00Z"),
			sum1(files["Vault-1.7.3.jar"]):        version("v1", "vault", "1.7.3", "Vault-1.7.3.jar", "2026-01-01T00:00:00Z"),
		}
	}
	mux.HandleFunc("POST /v2/version_files", func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Hashes []string }
		json.NewDecoder(r.Body).Decode(&body)
		all, out := byHash(), map[string]any{}
		for _, h := range body.Hashes {
			if v, ok := all[h]; ok {
				out[h] = v
			}
		}
		json.NewEncoder(w).Encode(out)
	})
	mux.HandleFunc("POST /v2/version_files/update", func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Hashes []string }
		json.NewDecoder(r.Body).Decode(&body)
		out := map[string]any{}
		for _, h := range body.Hashes {
			if h == sum1(files["EssentialsX-2.20.1.jar"]) || h == sum1(files["EssentialsX-2.21.0.jar"]) {
				out[h] = version("ess2", "ess", "2.21.0", "EssentialsX-2.21.0.jar", "2026-11-01T00:00:00Z")
			}
		}
		json.NewEncoder(w).Encode(out)
	})
	mux.HandleFunc("GET /v2/projects", func(w http.ResponseWriter, r *http.Request) {
		var ids []string
		json.Unmarshal([]byte(r.URL.Query().Get("ids")), &ids)
		out := []any{}
		for _, id := range ids {
			out = append(out, map[string]string{"id": id, "slug": id, "title": map[string]string{"ess": "EssentialsX", "vault": "Vault", "pack": "Faithful"}[id]})
		}
		json.NewEncoder(w).Encode(out)
	})
	mux.HandleFunc("GET /v2/search", func(w http.ResponseWriter, r *http.Request) {
		if f := r.URL.Query().Get("facets"); f != `[["categories:paper","categories:spigot","categories:bukkit"],["versions:1.21.4"]]` {
			t.Errorf("facets = %s", f)
		}
		json.NewEncoder(w).Encode(map[string]any{"total_hits": 2, "hits": []any{
			map[string]any{"project_id": "ess", "slug": "essentialsx", "title": "EssentialsX"},
			map[string]any{"project_id": "luckperms", "slug": "luckperms", "title": "LuckPerms"},
		}})
	})
	mux.HandleFunc("GET /data/{p}/versions/{v}/{name}", func(w http.ResponseWriter, r *http.Request) {
		w.Write(files[r.PathValue("name")])
	})
	srv = httptest.NewTLSServer(mux)
	t.Cleanup(srv.Close)
	u, _ := url.Parse(srv.URL)
	return &Modrinth{base: srv.URL + "/v2", cdn: u.Host, client: srv.Client()}, files
}

// paperFolder is a hand-made Paper server's folder with one old plugin
// and one plugin Modrinth doesn't know.
func paperFolder(t *testing.T, files map[string][]byte) string {
	t.Helper()
	dir := t.TempDir()
	write := func(rel, body string) {
		os.MkdirAll(filepath.Dir(filepath.Join(dir, rel)), 0o755)
		if err := os.WriteFile(filepath.Join(dir, rel), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("server.properties", "#Minecraft server properties\n#Fri Nov 29 2026\nmotd=A \\u00A7aGreen\\u00A7r Server\nmax-players=20\npvp=true\nrcon.password=hunter2\nenable-rcon=true\nlevel-name=world\nview-distance=10\n")
	write("plugins/EssentialsX-2.20.1.jar", string(files["EssentialsX-2.20.1.jar"]))
	write("plugins/MyOwnPlugin.jar", "homemade")
	write("plugins/EssentialsX/config.yml", "keep me")
	write("logs/latest.log", "[18:00:00] [Server thread/INFO]: Starting minecraft server version 1.21.4\n")
	return dir
}

func contentHandlers(t *testing.T, m *Modrinth, srvs ...Server) (http.Handler, string) {
	t.Helper()
	data := t.TempDir()
	store, err := Open(data)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range srvs {
		if err := store.SaveServer(s); err != nil {
			t.Fatal(err)
		}
	}
	mux := http.NewServeMux()
	register(mux, store, nil, nil, slog.New(slog.NewTextHandler(io.Discard, nil)), m)
	return mux, data
}

func req(h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
	return rec
}

func TestDetectPlatform(t *testing.T) {
	dir := t.TempDir()
	if p := detectPlatform(Server{}, dir); p.Software != "vanilla" || p.Kind != "" || p.Version != "" {
		t.Errorf("empty folder = %+v", p)
	}
	os.MkdirAll(filepath.Join(dir, "plugins"), 0o755)
	os.MkdirAll(filepath.Join(dir, "logs"), 0o755)
	os.WriteFile(filepath.Join(dir, "logs", "latest.log"), []byte("[Server thread/INFO]: Starting minecraft server version 1.21.4\n"), 0o644)
	if p := detectPlatform(Server{}, dir); p.Software != "paper" || p.Version != "1.21.4" || p.Folder != "plugins" || !slices.Contains(p.Loaders, "bukkit") {
		t.Errorf("paper folder = %+v", p)
	}
	managed := Server{Managed: &Managed{Settings: Values{"type": "FABRIC", "version": "1.20.1"}}}
	if p := detectPlatform(managed, dir); p.Software != "fabric" || p.Version != "1.20.1" || p.Kind != "mod" {
		t.Errorf("managed fabric = %+v", p)
	}
	managed.Managed.Settings["version"] = "LATEST" // falls back to the log
	if p := detectPlatform(managed, dir); p.Version != "1.21.4" {
		t.Errorf("LATEST = %+v", p)
	}
}

func TestContentFlow(t *testing.T) {
	m, files := fakeModrinth(t)
	dir := paperFolder(t, files)
	h, data := contentHandlers(t, m, Server{ID: "paper", Name: "Paper", Game: GameMinecraft, Container: "paper", Files: dir})

	// Installed: matched by hash, with an update; the homemade one stays a file.
	rec := req(h, "GET", "/api/servers/paper/content", "")
	var v contentView
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil || rec.Code != 200 {
		t.Fatalf("= %d %s", rec.Code, rec.Body)
	}
	if v.Platform.Software != "paper" || v.Platform.Version != "1.21.4" || !v.Writable || len(v.Items) != 2 {
		t.Fatalf("content = %+v", v)
	}
	ess := v.Items[0]
	if ess.Project == nil || ess.Project.Title != "EssentialsX" || ess.Version != "2.20.1" || ess.Update == nil || ess.Update.Version != "2.21.0" {
		t.Errorf("essentials = %+v", ess)
	}
	if own := v.Items[1]; own.File != "MyOwnPlugin.jar" || own.Project != nil {
		t.Errorf("own plugin = %+v", own)
	}

	// Search marks what's installed.
	rec = req(h, "GET", "/api/servers/paper/content/search?kind=plugin&q=ess", "")
	if !strings.Contains(rec.Body.String(), `"project_id":"ess","slug":"essentialsx","title":"EssentialsX","description":"","author":"","icon_url":"","downloads":0,"display_categories":null,"project_type":"","installed":true`) ||
		!strings.Contains(rec.Body.String(), `"title":"LuckPerms","description":"","author":"","icon_url":"","downloads":0,"display_categories":null,"project_type":"","installed":false`) {
		t.Errorf("search = %s", rec.Body)
	}
	if rec := req(h, "GET", "/api/servers/paper/content/search?kind=mod", ""); rec.Code != 400 {
		t.Errorf("mods on paper = %d", rec.Code)
	}

	// Update: the old jar goes to a backup, the new one and its dependency come in.
	rec = req(h, "POST", "/api/servers/paper/content/update", `{"kind":"plugin","file":"EssentialsX-2.20.1.jar"}`)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "Updated EssentialsX-2.21.0.jar") || !strings.Contains(rec.Body.String(), "Added Vault-1.7.3.jar") {
		t.Fatalf("update = %d %s", rec.Code, rec.Body)
	}
	plugins := func() []string {
		e, _ := os.ReadDir(filepath.Join(dir, "plugins"))
		var out []string
		for _, f := range e {
			out = append(out, f.Name())
		}
		return out
	}
	if got := plugins(); !slices.Equal(got, []string{"EssentialsX", "EssentialsX-2.21.0.jar", "MyOwnPlugin.jar", "Vault-1.7.3.jar"}) {
		t.Errorf("plugins = %v", got)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "plugins", "EssentialsX", "config.yml")); string(b) != "keep me" {
		t.Error("a plugin's own folder was touched")
	}
	var res changeResult
	json.Unmarshal(rec.Body.Bytes(), &res)
	if old, _ := os.ReadFile(filepath.Join(data, "backups", "paper", res.Backup, "files", "plugins", "EssentialsX-2.20.1.jar")); string(old) != "ess old" {
		t.Errorf("backup of the old jar = %q", old)
	}

	// Undo: the old jar is back, the added ones go (into another backup).
	rec = req(h, "POST", "/api/servers/paper/backups/"+res.Backup+"/restore", "")
	if rec.Code != 200 {
		t.Fatalf("restore = %d %s", rec.Code, rec.Body)
	}
	if got := plugins(); !slices.Equal(got, []string{"EssentialsX", "EssentialsX-2.20.1.jar", "MyOwnPlugin.jar"}) {
		t.Errorf("after undo = %v", got)
	}
	var list []backupManifest
	json.Unmarshal(req(h, "GET", "/api/servers/paper/backups", "").Body.Bytes(), &list)
	if len(list) != 2 || !strings.HasPrefix(list[0].Label, "Undid") {
		t.Errorf("backups = %+v", list)
	}

	// Remove = into a backup, never gone.
	rec = req(h, "DELETE", "/api/servers/paper/content", `{"kind":"plugin","file":"MyOwnPlugin.jar"}`)
	if rec.Code != 200 || slices.Contains(plugins(), "MyOwnPlugin.jar") {
		t.Fatalf("remove = %d %s", rec.Code, rec.Body)
	}
	json.Unmarshal(rec.Body.Bytes(), &res)
	if b, _ := os.ReadFile(filepath.Join(data, "backups", "paper", res.Backup, "files", "plugins", "MyOwnPlugin.jar")); string(b) != "homemade" {
		t.Error("removed plugin not in the backup")
	}

	// Refusals.
	for _, tt := range []struct{ method, path, body, want string }{
		{"DELETE", "/api/servers/paper/content", `{"kind":"plugin","file":"../server.properties"}`, "file name"},
		{"DELETE", "/api/servers/paper/content", `{"kind":"plugin","file":"EssentialsX"}`, "file name"},
		{"DELETE", "/api/servers/paper/content", `{"kind":"mod","file":"x.jar"}`, "no mods"},
		{"POST", "/api/servers/paper/content", `{"kind":"plugin","project":"bad"}`, "SHA-512"},
		{"POST", "/api/servers/paper/content", `{"kind":"plugin","project":"../x"}`, "Modrinth project"},
		{"POST", "/api/servers/paper/backups/nope/restore", ``, "no such backup"},
	} {
		if rec := req(h, tt.method, tt.path, tt.body); rec.Code < 400 || !strings.Contains(rec.Body.String(), tt.want) {
			t.Errorf("%s %s %s = %d %s, want %q", tt.method, tt.path, tt.body, rec.Code, rec.Body, tt.want)
		}
	}
	if slices.Contains(plugins(), "Bad-1.0.jar") {
		t.Error("a file with the wrong hash was written")
	}

	// Resource pack: a CDN link + its SHA-1 in server.properties.
	rec = req(h, "POST", "/api/servers/paper/content", `{"kind":"resourcepack","project":"pack"}`)
	props, _ := readProperties(dir)
	if rec.Code != 200 || !strings.Contains(unescapeProperty(props["resource-pack"]), "/Faithful-32x.zip") || props["resource-pack-sha1"] != sum1(files["Faithful-32x.zip"]) {
		t.Errorf("resource pack = %d %s, %v", rec.Code, rec.Body, props)
	}
}

func TestPropertiesEditor(t *testing.T) {
	m, files := fakeModrinth(t)
	dir := paperFolder(t, files)
	h, _ := contentHandlers(t, m, Server{ID: "paper", Name: "Paper", Game: GameMinecraft, Container: "paper", Files: dir})
	before, _ := os.ReadFile(filepath.Join(dir, "server.properties"))

	rec := req(h, "GET", "/api/servers/paper/properties", "")
	body := rec.Body.String()
	if rec.Code != 200 || strings.Contains(body, "hunter2") || !strings.Contains(body, `"value":"A §aGreen§r Server"`) || !strings.Contains(body, `"key":"rcon.password"`) {
		t.Fatalf("= %d %s", rec.Code, body)
	}

	rec = req(h, "PUT", "/api/servers/paper/properties", `{"values":{"motd":"Summer: §bfun","pvp":"false","spawn-protection":"0"}}`)
	if rec.Code != 200 {
		t.Fatalf("put = %d %s", rec.Code, rec.Body)
	}
	after, _ := os.ReadFile(filepath.Join(dir, "server.properties"))
	want := strings.Replace(strings.Replace(string(before), "motd=A \\u00A7aGreen\\u00A7r Server", "motd=Summer\\: \\u00A7bfun", 1), "pvp=true", "pvp=false", 1) + "spawn-protection=0\n"
	if string(after) != want {
		t.Errorf("file =\n%s\nwant\n%s", after, want)
	}
	for _, bad := range []string{
		`{"values":{"rcon.password":"x"}}`,
		`{"values":{"server-port":"1"}}`,
		`{"values":{"pvp":"maybe"}}`,
		`{"values":{"max-players":"0"}}`,
		`{"values":{"motd":"a\nenable-rcon=false"}}`,
		`{"values":{"bad key":"x"}}`,
		`{"values":{}}`,
	} {
		if rec := req(h, "PUT", "/api/servers/paper/properties", bad); rec.Code != 400 {
			t.Errorf("%s = %d %s", bad, rec.Code, rec.Body)
		}
	}
	if again, _ := os.ReadFile(filepath.Join(dir, "server.properties")); string(again) != want {
		t.Error("a refused change wrote the file")
	}
}

func TestPropertyEscaping(t *testing.T) {
	for _, s := range []string{"plain", "a:b=c", `back\slash`, "§aGreen", "😀", " leading", "#hash !bang"} {
		if got := unescapeProperty(escapeProperty(s)); got != s {
			t.Errorf("%q → %q → %q", s, escapeProperty(s), got)
		}
	}
}

func TestContentWithoutFolder(t *testing.T) {
	m, _ := fakeModrinth(t)
	h, _ := contentHandlers(t, m, Server{ID: "mc", Name: "MC", Game: GameMinecraft, Container: "mc"})
	if rec := req(h, "GET", "/api/servers/mc/content", ""); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"files":false`) {
		t.Errorf("content = %d %s", rec.Code, rec.Body)
	}
	if rec := req(h, "POST", "/api/servers/mc/content", `{"kind":"plugin","project":"ess"}`); rec.Code != 409 {
		t.Errorf("install without folder = %d %s", rec.Code, rec.Body)
	}
}
