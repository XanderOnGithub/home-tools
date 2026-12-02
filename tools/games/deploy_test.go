package games

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestCheckValues(t *testing.T) {
	fields := allFields(minecraftAdapter{})
	tests := []struct {
		name string
		raw  map[string]string
		ok   bool
	}{
		{"defaults", map[string]string{}, true},
		{"set", map[string]string{"name": "Summer", "type": "FABRIC", "version": "1.21.4", "max_players": "8"}, true},
		{"unknown key", map[string]string{"maxplayers": "8"}, false},
		{"empty name", map[string]string{"name": " "}, false},
		{"name too long", map[string]string{"name": strings.Repeat("a", 41)}, false},
		{"bad select", map[string]string{"type": "BUKKIT"}, false},
		{"not a number", map[string]string{"max_players": "ten"}, false},
		{"out of range", map[string]string{"max_players": "0"}, false},
		{"low port", map[string]string{"port": "80"}, false},
		{"bad version", map[string]string{"version": "latest; rm -rf"}, false},
		{"bad toggle", map[string]string{"whitelist": "yes"}, false},
		{"line break", map[string]string{"motd": "hi\nthere"}, false},
		{"quote in motd", map[string]string{"motd": `say "hi"`}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v, err := checkValues(fields, tt.raw)
			if (err == nil) != tt.ok {
				t.Fatalf("err = %v, want ok %v", err, tt.ok)
			}
			if err != nil && !errors.Is(err, ErrInvalid) {
				t.Errorf("err = %v, want ErrInvalid", err)
			}
			if tt.name == "defaults" && (v.Str("type") != "PAPER" || v.Int("port") != 25565 || v.Str("name") != "Minecraft") {
				t.Errorf("defaults = %v", v)
			}
		})
	}
}

func TestValheimBuildRules(t *testing.T) {
	fields := allFields(valheimAdapter{})
	tests := []struct {
		name string
		raw  map[string]string
		ok   bool
	}{
		{"ok", map[string]string{"name": "Vikings", "password": "skol42"}, true},
		{"no password", map[string]string{"name": "Vikings"}, false},
		{"short password", map[string]string{"name": "Vikings", "password": "abc"}, false},
		{"password in name", map[string]string{"name": "Viking Home", "password": "viking"}, false},
		{"bad world", map[string]string{"name": "Vikings", "password": "skol42", "world": "My World"}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v, err := checkValues(fields, tt.raw)
			if err == nil {
				_, err = valheimAdapter{}.Build(v)
			}
			if (err == nil) != tt.ok {
				t.Errorf("err = %v, want ok %v", err, tt.ok)
			}
		})
	}
}

func TestSlugAndFreeID(t *testing.T) {
	for in, want := range map[string]string{"Summer Craft!": "summer-craft", "  ": "minecraft", "Ünïcode": "n-code", "a--b": "a-b"} {
		if got := slug(in, "minecraft"); got != want {
			t.Errorf("slug(%q) = %q, want %q", in, got, want)
		}
	}
	if got := freeID("mc", map[string]bool{"mc": true, "mc-2": true}); got != "mc-3" {
		t.Errorf("freeID = %q", got)
	}
}

func TestGameOfImage(t *testing.T) {
	for in, want := range map[string]Game{
		"itzg/minecraft-server:java21":         GameMinecraft,
		"docker.io/itzg/minecraft-server":      GameMinecraft,
		"lloesche/valheim-server@sha256:abc":   GameValheim,
		"mbround18/valheim:latest":             GameValheim,
		"localhost:5000/itzg/minecraft-server": "",
		"nginx:latest":                         "",
	} {
		if got := gameOfImage(in); got != want {
			t.Errorf("gameOfImage(%q) = %q, want %q", in, got, want)
		}
	}
}

// fakeZima answers like ZimaOS's app management API. It records installs
// and uninstalls; the first call after sign-in answers 401 once when
// expire is set, to test signing in again.
type fakeZima struct {
	mu         sync.Mutex
	logins     int
	installs   []string // compose bodies of real installs
	dryRuns    int
	uninstalls []string // "id?query"
	applies    []string // "id body" of settings changes (PUT)
	apps       string   // JSON of data for GET compose
	expire     bool
	refuse     string // install answers 400 with this message
}

func (f *fakeZima) server(t *testing.T) *ZimaOS {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/users/login", func(w http.ResponseWriter, r *http.Request) {
		var c map[string]string
		json.NewDecoder(r.Body).Decode(&c)
		if c["username"] != "casa" || c["password"] != "secret" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		f.mu.Lock()
		f.logins++
		f.mu.Unlock()
		w.Write([]byte(`{"success":200,"message":"ok","data":{"token":{"access_token":"tok","refresh_token":"r","expires_at":1}}}`))
	})
	auth := func(w http.ResponseWriter, r *http.Request) bool {
		f.mu.Lock()
		defer f.mu.Unlock()
		if r.Header.Get("Authorization") != "tok" || f.expire {
			f.expire = false
			w.WriteHeader(http.StatusUnauthorized)
			return false
		}
		return true
	}
	mux.HandleFunc("GET /v2/app_management/compose", func(w http.ResponseWriter, r *http.Request) {
		if !auth(w, r) {
			return
		}
		apps := f.apps
		if apps == "" {
			apps = "{}"
		}
		w.Write([]byte(`{"message":"ok","data":` + apps + `}`))
	})
	mux.HandleFunc("POST /v2/app_management/compose", func(w http.ResponseWriter, r *http.Request) {
		if !auth(w, r) {
			return
		}
		if ct := r.Header.Get("Content-Type"); ct != "application/yaml" {
			t.Errorf("install Content-Type = %q", ct)
		}
		if r.URL.Query().Get("check_port_conflict") != "true" {
			t.Errorf("install without port check: %q", r.URL.RawQuery)
		}
		if f.refuse != "" {
			w.WriteHeader(http.StatusBadRequest)
			w.Write([]byte(`{"message":"` + f.refuse + `"}`))
			return
		}
		body, _ := io.ReadAll(r.Body)
		f.mu.Lock()
		defer f.mu.Unlock()
		if r.URL.Query().Get("dry_run") == "true" {
			f.dryRuns++
		} else {
			f.installs = append(f.installs, string(body))
		}
		w.Write([]byte(`{"message":"ok"}`))
	})
	mux.HandleFunc("PUT /v2/app_management/compose/{id}", func(w http.ResponseWriter, r *http.Request) {
		if !auth(w, r) {
			return
		}
		body, _ := io.ReadAll(r.Body)
		f.mu.Lock()
		f.applies = append(f.applies, r.PathValue("id")+" "+string(body))
		f.mu.Unlock()
		w.Write([]byte(`{"message":"ok"}`))
	})
	mux.HandleFunc("DELETE /v2/app_management/compose/{id}", func(w http.ResponseWriter, r *http.Request) {
		if !auth(w, r) {
			return
		}
		f.mu.Lock()
		f.uninstalls = append(f.uninstalls, r.PathValue("id")+"?"+r.URL.RawQuery)
		f.mu.Unlock()
		w.Write([]byte(`{"message":"ok"}`))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return NewZimaOS(srv.URL, "casa", "secret")
}

// fakeNewDocker answers for any container: running, and a log line saying
// it's ready.
func fakeNewDocker(t *testing.T) *Docker {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1.41/containers/{name}/json", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"State":{"Status":"running","Running":true,"StartedAt":"2026-11-29T18:00:00Z"},"Config":{"Tty":true}}`))
	})
	mux.HandleFunc("GET /v1.41/containers/{name}/logs", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("2026-11-29T18:00:30Z [Server thread/INFO]: Done (12.3s)! For help, type \"help\"\n"))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return &Docker{client: srv.Client(), base: srv.URL}
}

func newDeployHandlers(t *testing.T, zima *ZimaOS, servers ...Server) (http.Handler, *Store, *Deployer) {
	t.Helper()
	dir := t.TempDir()
	store, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range servers {
		if err := store.SaveServer(s); err != nil {
			t.Fatal(err)
		}
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	d := NewDeployer(zima, "/DATA/AppData", NewAudit(dir, log))
	d.Address = "192.168.1.5"
	mux := http.NewServeMux()
	Register(mux, store, fakeNewDocker(t), d, log)
	return mux, store, d
}

func send(h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
	return rec
}

func TestDeployFlow(t *testing.T) {
	zf := &fakeZima{expire: true}
	h, store, d := newDeployHandlers(t, zf.server(t))
	req := `{"game":"minecraft","values":{"name":"Summer Craft","type":"FABRIC","version":"1.21.4"}}`

	rec := send(h, "POST", "/api/deploy/check", req)
	if rec.Code != http.StatusOK {
		t.Fatalf("check = %d %s", rec.Code, rec.Body)
	}
	var review Review
	json.Unmarshal(rec.Body.Bytes(), &review)
	if review.ServerID != "summer-craft" || !strings.Contains(rec.Body.String(), "/DATA/AppData/summer-craft") {
		t.Errorf("review = %s", rec.Body)
	}
	if zf.dryRuns != 1 || len(zf.installs) != 0 || zf.logins != 2 { // signed in again after the 401
		t.Errorf("dry runs %d, installs %d, logins %d", zf.dryRuns, len(zf.installs), zf.logins)
	}

	rec = send(h, "POST", "/api/deploy", req)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("deploy = %d %s", rec.Code, rec.Body)
	}
	var job Job
	json.Unmarshal(rec.Body.Bytes(), &job)
	deadline := time.Now().Add(5 * time.Second)
	for {
		j := d.Job(job.ID)
		if j.Done {
			if j.Error != "" {
				t.Fatalf("job failed: %+v", j)
			}
			for _, s := range j.Steps {
				if s.State != StepDone {
					t.Errorf("step %q = %s", s.Label, s.State)
				}
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("job not done: %+v", j)
		}
		time.Sleep(10 * time.Millisecond)
	}

	if len(zf.installs) != 1 {
		t.Fatalf("installs = %d", len(zf.installs))
	}
	var compose struct {
		Name     string `json:"name"`
		Services map[string]struct {
			Image         string            `json:"image"`
			ContainerName string            `json:"container_name"`
			Env           map[string]string `json:"environment"`
			Ports         []string          `json:"ports"`
			Volumes       []map[string]string
		} `json:"services"`
		XCasaOS map[string]any `json:"x-casaos"`
	}
	if err := json.Unmarshal([]byte(zf.installs[0]), &compose); err != nil {
		t.Fatal(err)
	}
	svc := compose.Services["summer-craft"]
	if compose.Name != "summer-craft" || svc.ContainerName != "summer-craft" || svc.Image != "itzg/minecraft-server:latest" ||
		svc.Env["TYPE"] != "FABRIC" || svc.Env["EULA"] != "TRUE" || svc.Env["RCON_PASSWORD"] == "" ||
		strings.Join(svc.Ports, ",") != "25565:25565/tcp,25575:25575/tcp" ||
		len(svc.Volumes) != 1 || svc.Volumes[0]["source"] != "/DATA/AppData/summer-craft/data" || compose.XCasaOS["main"] != "summer-craft" {
		t.Errorf("compose = %s", zf.installs[0])
	}

	srv, ok := store.Server("summer-craft")
	if !ok || srv.Managed == nil || srv.Managed.App != "summer-craft" || srv.Query != "192.168.1.5:25575" ||
		srv.RCONPassword != svc.Env["RCON_PASSWORD"] || srv.Managed.Settings["version"] != "1.21.4" {
		t.Errorf("registered = %+v", srv)
	}
	if !strings.Contains(send(h, "GET", "/api/servers", "").Body.String(), `"address":"192.168.1.5:25565"`) {
		t.Error("list has no address")
	}

	// Same ports again: refused before ZimaOS is asked; the next name is free.
	rec = send(h, "POST", "/api/deploy/check", req)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "already used by Summer Craft") {
		t.Errorf("port conflict = %d %s", rec.Code, rec.Body)
	}
	rec = send(h, "POST", "/api/deploy/check", `{"game":"minecraft","values":{"name":"Summer Craft","port":"25566","rcon_port":"25576"}}`)
	if !strings.Contains(rec.Body.String(), `"server_id":"summer-craft-2"`) {
		t.Errorf("second server = %d %s", rec.Code, rec.Body)
	}

	// Removing needs the exact name; files stay unless asked.
	if rec := send(h, "DELETE", "/api/servers/summer-craft", `{"confirm":"summer craft"}`); rec.Code != http.StatusBadRequest {
		t.Errorf("remove without the exact name = %d", rec.Code)
	}
	if rec := send(h, "DELETE", "/api/servers/summer-craft", `{"confirm":"Summer Craft"}`); rec.Code != http.StatusNoContent {
		t.Fatalf("remove = %d %s", rec.Code, rec.Body)
	}
	if srv, _ := store.Server("summer-craft"); !srv.Archived {
		t.Error("not archived after remove")
	}
	if strings.Join(zf.uninstalls, "|") != "summer-craft?delete_config_folder=false" {
		t.Errorf("uninstalls = %q", zf.uninstalls)
	}

	entries, err := d.audit.Recent("summer-craft", 10)
	if err != nil || len(entries) != 2 || entries[0].Action != "remove" || entries[1].Action != "create" || !entries[1].OK {
		t.Errorf("audit = %+v, %v", entries, err)
	}
}

func TestDeployRefusals(t *testing.T) {
	zf := &fakeZima{}
	h, _, _ := newDeployHandlers(t, zf.server(t), Server{ID: "old", Name: "Old", Game: GameMinecraft, Container: "old"})
	tests := []struct {
		name, body string
		want       int
		has        string
	}{
		{"unknown game", `{"game":"doom","values":{}}`, 400, "can't create"},
		{"unknown field", `{"game":"valheim","values":{"name":"V","password":"skol42","admin":"x"}}`, 400, "unknown setting"},
		{"compose from browser", `{"game":"minecraft","values":{},"compose":"services: {}"}`, 400, ""},
		{"same ports", `{"game":"minecraft","values":{"port":"25565","rcon_port":"25565"}}`, 400, "must differ"},
	}
	for _, tt := range tests {
		rec := send(h, "POST", "/api/deploy/check", tt.body)
		if rec.Code != tt.want || !strings.Contains(rec.Body.String(), tt.has) {
			t.Errorf("%s: %d %s", tt.name, rec.Code, rec.Body)
		}
	}
	// An existing container's name isn't reused.
	rec := send(h, "POST", "/api/deploy/check", `{"game":"minecraft","values":{"name":"Old"}}`)
	if !strings.Contains(rec.Body.String(), `"server_id":"old-2"`) {
		t.Errorf("name clash = %s", rec.Body)
	}
	// ZimaOS's own refusal comes through, worded as a 400.
	zf.refuse = "port 25565 is already in use by app big-bear-minecraft"
	rec = send(h, "POST", "/api/deploy/check", `{"game":"minecraft","values":{}}`)
	if rec.Code != 400 || !strings.Contains(rec.Body.String(), "big-bear-minecraft") {
		t.Errorf("zimaos refusal = %d %s", rec.Code, rec.Body)
	}
	// Servers added by hand can't be removed from here.
	if rec := send(h, "DELETE", "/api/servers/old", `{"confirm":"Old"}`); rec.Code != 400 {
		t.Errorf("remove unmanaged = %d", rec.Code)
	}
}

func TestDeployOff(t *testing.T) {
	h, _, _ := newDeployHandlers(t, nil)
	rec := send(h, "GET", "/api/catalog", "")
	var c catalog
	json.Unmarshal(rec.Body.Bytes(), &c)
	if c.Ready || !strings.Contains(c.Reason, "ZIMAOS_USERNAME") || len(c.Games) != len(adapters) || c.Games[0].Fields[0].Key != "name" {
		t.Errorf("catalog = %s", rec.Body)
	}
	if rec := send(h, "POST", "/api/deploy", `{"game":"minecraft","values":{}}`); rec.Code != http.StatusServiceUnavailable {
		t.Errorf("deploy without ZimaOS = %d", rec.Code)
	}
	if rec := send(h, "GET", "/api/discovered", ""); rec.Code != 200 || rec.Body.String() != "[]" {
		t.Errorf("discovered without ZimaOS = %d %s", rec.Code, rec.Body)
	}
}

func TestDiscovered(t *testing.T) {
	zf := &fakeZima{apps: `{
		"big-bear-minecraft": {"status":"running","store_info":{"title":{"custom":"Minecraft"}},
			"compose":{"services":{"minecraft":{"container_name":"big-bear-minecraft","image":"itzg/minecraft-server:java21"}}}},
		"valheim": {"status":"exited","store_info":{"title":{"en_us":"Valheim"}},
			"compose":{"services":[{"name":"valheim","container_name":"valheim","image":"lloesche/valheim-server"}]}},
		"jellyfin": {"status":"running","compose":{"services":{"jellyfin":{"image":"jellyfin/jellyfin"}}}}
	}`}
	h, _, _ := newDeployHandlers(t, zf.server(t), Server{ID: "vh", Name: "Valheim", Game: GameValheim, Container: "valheim"})
	var got []discovered
	json.Unmarshal(send(h, "GET", "/api/discovered", "").Body.Bytes(), &got)
	if len(got) != 1 || got[0].App != "big-bear-minecraft" || got[0].Game != GameMinecraft || got[0].Title != "Minecraft" {
		t.Errorf("discovered = %+v", got)
	}
}

func TestZimaOSBadLogin(t *testing.T) {
	zf := &fakeZima{}
	z := zf.server(t)
	z.password = "wrong"
	if _, err := z.Apps(t.Context()); !errors.Is(err, ErrZimaOSAuth) {
		t.Errorf("err = %v, want ErrZimaOSAuth", err)
	}
}

func TestAuditTornLine(t *testing.T) {
	dir := t.TempDir()
	a := NewAudit(dir, slog.New(slog.NewTextHandler(io.Discard, nil)))
	a.Record("start", "mc", true, "")
	a.append([]byte(`{"at":"2026-`)) // a crash mid-write
	a.Record("stop", "mc", true, "")
	got, err := a.Recent("", 10)
	if err != nil || len(got) != 2 || got[0].Action != "stop" || got[1].Action != "start" {
		t.Errorf("recent = %+v, %v", got, err)
	}
}

func TestZimaOSUnreachableSaysWhy(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	for base, want := range map[string]string{
		"http://127.0.0.1:1":          "nothing answers at http://127.0.0.1:1",
		"http://no-such-host.invalid": "can't find no-such-host.invalid",
	} {
		d := NewDeployer(NewZimaOS(base, "casa", "secret"), "/DATA/AppData", nil)
		d.log = log
		_, err := d.zima.Apps(t.Context())
		if got := d.zimaErr("couldn't list", err).Error(); !strings.Contains(got, want) {
			t.Errorf("%s: %q, want it to say %q", base, got, want)
		}
	}
}

func TestZimaOSSignInBackoff(t *testing.T) {
	zf := &fakeZima{}
	z := zf.server(t)
	z.password = "wrong"
	now := time.Date(2026, 11, 29, 21, 0, 0, 0, time.UTC)
	z.now = func() time.Time { return now }
	attempts := 0
	for range 5 { // five page loads in a row: one sign-in
		if _, err := z.Apps(t.Context()); !errors.Is(err, ErrZimaOSAuth) {
			t.Fatalf("err = %v", err)
		}
		attempts++
	}
	z.password = "secret" // fixed (in real life: the app restarted)
	if _, err := z.Apps(t.Context()); err == nil {
		t.Error("signed in again before the backoff ended")
	}
	now = now.Add(signInBackoff + time.Second)
	if _, err := z.Apps(t.Context()); err != nil {
		t.Errorf("after the backoff: %v", err)
	}
	if zf.logins != 1 {
		t.Errorf("successful logins = %d, want 1", zf.logins)
	}
}
