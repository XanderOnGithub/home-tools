package games

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestServerArgs(t *testing.T) {
	s, rest := parseServerArgs("-crossplay -preset hard -modifier raids none -setkey nomap -instanceid 1")
	if s.Preset != "hard" || s.Modifiers["raids"] != "none" || len(s.Keys) != 1 || strings.Join(rest, " ") != "-crossplay -instanceid 1" {
		t.Fatalf("parse = %+v %v", s, rest)
	}
	s.Preset, s.Modifiers = "", map[string]string{"combat": "hard", "portals": ""}
	if got := serverArgs(s, rest); got != "-crossplay -instanceid 1 -modifier combat hard -setkey nomap" {
		t.Errorf("args = %q", got)
	}
}

func TestValheimSettings(t *testing.T) {
	f := &fakeZima{apps: `{"valheim":{"status":"running","store_info":{"title":{"custom":"Valheim"}},"compose":{"name":"valheim","services":{"valheim":{"image":"lloesche/valheim-server","container_name":"valheim","environment":{"WORLD_NAME":"Midgard","SERVER_ARGS":"-crossplay","SERVER_PASS":"secret1"},"volumes":[{"type":"bind","source":"/media/Vault/Servers/Valheim/Config","target":"/config"}]}},"x-casaos":{"main":"valheim"}}}}`}
	h, store, _ := newDeployHandlers(t, f.server(t), Server{ID: "valheim", Name: "Vikings", Game: GameValheim, Container: "valheim"})

	rec := send(h, "GET", "/api/servers/valheim/valheim/settings", "")
	var v vhSettingsView
	json.Unmarshal(rec.Body.Bytes(), &v)
	if rec.Code != 200 || !v.Available || v.Settings.World != "Midgard" || v.Settings.Mods {
		t.Fatalf("GET = %d %s", rec.Code, rec.Body)
	}
	if strings.Contains(rec.Body.String(), "secret1") {
		t.Error("the server password reached the browser")
	}

	rec = send(h, "PUT", "/api/servers/valheim/valheim/settings", `{"mods":true,"world":"Midgard","preset":"","modifiers":{"raids":"none"},"keys":["nomap"]}`)
	if rec.Code != 200 || len(f.applies) != 1 {
		t.Fatalf("PUT = %d %s, applies %d", rec.Code, rec.Body, len(f.applies))
	}
	id, body, _ := strings.Cut(f.applies[0], " ")
	var project map[string]any
	if id != "valheim" || json.Unmarshal([]byte(body), &project) != nil {
		t.Fatalf("applied %q", f.applies[0])
	}
	env := project["services"].(map[string]any)["valheim"].(map[string]any)["environment"].(map[string]any)
	if env["BEPINEX"] != "true" || env["SERVER_ARGS"] != "-crossplay -modifier raids none -setkey nomap" || env["SERVER_PASS"] != "secret1" {
		t.Errorf("env = %v", env)
	}
	if project["x-casaos"] == nil || !strings.Contains(body, "/media/Vault/Servers/Valheim/Config") {
		t.Error("other settings were lost")
	}

	// A copy was kept; Undo applies it again.
	hist := (&handlers{store: store}).appCopies(Server{ID: "valheim"})
	if len(hist) != 1 || !strings.Contains(hist[0].Label, "Turned mods on") {
		t.Fatalf("history = %+v", hist)
	}
	if rec := send(h, "POST", "/api/servers/valheim/valheim/settings/"+hist[0].ID+"/undo", ""); rec.Code != 200 || len(f.applies) != 2 || strings.Contains(f.applies[1], "BEPINEX") {
		t.Fatalf("undo = %d %s; %v", rec.Code, rec.Body, f.applies)
	}

	// Nothing changed = nothing applied (no restart); bad input refused.
	send(h, "PUT", "/api/servers/valheim/valheim/settings", `{"mods":false,"world":"Midgard","preset":"","modifiers":{},"keys":[]}`)
	if len(f.applies) != 2 {
		t.Errorf("a no-op change was applied: %d", len(f.applies))
	}
	for _, body := range []string{
		`{"mods":true,"world":"../x","preset":"","modifiers":{},"keys":[]}`,
		`{"mods":true,"world":"W","preset":"godmode","modifiers":{},"keys":[]}`,
		`{"mods":true,"world":"W","preset":"","modifiers":{"combat":"; rm -rf"},"keys":[]}`,
		`{"mods":true,"world":"W","preset":"","modifiers":{},"keys":["admin"]}`,
	} {
		if rec := send(h, "PUT", "/api/servers/valheim/valheim/settings", body); rec.Code != 400 {
			t.Errorf("%s = %d", body, rec.Code)
		}
	}
}
