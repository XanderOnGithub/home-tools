package games

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

// buildOf checks raw against a's fields and builds it.
func buildOf(t *testing.T, a Adapter, raw map[string]string) (Build, error) {
	t.Helper()
	v, err := checkValues(allFields(a), raw)
	if err != nil {
		return Build{}, err
	}
	return a.Build(v)
}

func TestNewGameBuildRules(t *testing.T) {
	tests := []struct {
		name string
		a    Adapter
		raw  map[string]string
		ok   bool
	}{
		{"terraria vanilla", terrariaAdapter{}, map[string]string{"name": "Dig"}, true},
		{"terraria tmodloader with mods", terrariaAdapter{}, map[string]string{"name": "Dig", "flavor": "tmodloader", "mods": "2824688072, 2824688266"}, true},
		{"terraria mods need tmodloader", terrariaAdapter{}, map[string]string{"name": "Dig", "mods": "2824688072"}, false},
		{"terraria bad mod list", terrariaAdapter{}, map[string]string{"name": "Dig", "flavor": "tmodloader", "mods": "calamity"}, false},
		{"terraria bad world", terrariaAdapter{}, map[string]string{"name": "Dig", "world": "My World"}, false},
		{"zomboid", zomboidAdapter{}, map[string]string{"name": "Knox", "admin_password": "brains"}, true},
		{"zomboid needs admin password", zomboidAdapter{}, map[string]string{"name": "Knox"}, false},
		{"zomboid short admin password", zomboidAdapter{}, map[string]string{"name": "Knox", "admin_password": "abc"}, false},
		{"zomboid ports overlap", zomboidAdapter{}, map[string]string{"name": "Knox", "admin_password": "brains", "steam_port": "16262"}, false},
		{"7 days to die", sevenDaysAdapter{}, map[string]string{"name": "Horde"}, true},
		{"enshrouded", enshroudedAdapter{}, map[string]string{"name": "Shroud", "password": "flame1"}, true},
		{"enshrouded needs password", enshroudedAdapter{}, map[string]string{"name": "Shroud"}, false},
		{"enshrouded too many slots", enshroudedAdapter{}, map[string]string{"name": "Shroud", "password": "flame1", "slots": "17"}, false},
		{"enshrouded bad name", enshroudedAdapter{}, map[string]string{"name": "Shr$ud", "password": "flame1"}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b, err := buildOf(t, tt.a, tt.raw)
			if (err == nil) != tt.ok {
				t.Fatalf("err = %v, want ok %v", err, tt.ok)
			}
			if err != nil {
				return
			}
			if b.Image == "" || len(b.Ports) == 0 || len(b.Volumes) == 0 || b.ReadyLog == "" || b.ReadyMinutes == 0 {
				t.Errorf("incomplete build: %+v", b)
			}
			if gameOfImage(b.Image) != tt.a.Info().ID {
				t.Errorf("gameOfImage(%q) = %q, want %q", b.Image, gameOfImage(b.Image), tt.a.Info().ID)
			}
			for _, r := range b.Summary { // no secrets in the review
				for _, secret := range []string{"brains", "flame1"} {
					if strings.Contains(r.Value, secret) {
						t.Errorf("summary shows a password: %+v", r)
					}
				}
			}
		})
	}
}

func TestTerrariaFlavors(t *testing.T) {
	b, err := buildOf(t, terrariaAdapter{}, map[string]string{"name": "Dig", "world": "Isle", "password": "pick", "port": "7778"})
	if err != nil {
		t.Fatal(err)
	}
	cmd := strings.Join(b.Command, " ")
	if !b.Console || !strings.Contains(cmd, "-world /root/.local/share/Terraria/Worlds/Isle.wld -autocreate 2") ||
		!strings.Contains(cmd, "-port 7778") || !strings.Contains(cmd, "-password pick") {
		t.Errorf("vanilla: console %v, command %q", b.Console, cmd)
	}
	b, err = buildOf(t, terrariaAdapter{}, map[string]string{"name": "Dig", "flavor": "tmodloader"})
	if err != nil {
		t.Fatal(err)
	}
	if b.Command != nil || b.Env["TMOD_PASS"] != "N/A" || b.Env["TMOD_WORLDNAME"] != "World" || b.Env["TMOD_AUTODOWNLOAD"] != "" {
		t.Errorf("tmodloader: command %v, env %v", b.Command, b.Env)
	}
}

func TestZomboidRCON(t *testing.T) {
	b, err := buildOf(t, zomboidAdapter{}, map[string]string{"name": "Knox", "admin_password": "brains"})
	if err != nil {
		t.Fatal(err)
	}
	if b.Server.RCONPassword == "" || b.Env["RCONPASSWORD"] != b.Server.RCONPassword || !strings.HasSuffix(b.Server.Query, ":27015") {
		t.Errorf("rcon: server %+v, env password %q", b.Server, b.Env["RCONPASSWORD"])
	}
	srv := Server{ID: "knox", Name: "Knox", Game: GameZomboid, Container: "knox", Query: "10.0.0.2:27015", RCONPassword: "x"}
	if err := srv.Validate(); err != nil {
		t.Errorf("zomboid with RCON: %v", err)
	}
	srv.Game = GameEnshrouded
	if err := srv.Validate(); err == nil {
		t.Error("enshrouded with an RCON password passed")
	}
}

func TestParseZomboidPlayers(t *testing.T) {
	p, err := parseZomboidPlayers("Players connected (2): \n-Ragnhild\n-Bob\n")
	if err != nil || p.Online != 2 || !slices.Equal(p.Names, []string{"Ragnhild", "Bob"}) {
		t.Errorf("got %+v, %v", p, err)
	}
	p, err = parseZomboidPlayers("Players connected (0): \n")
	if err != nil || p.Online != 0 || len(p.Names) != 0 {
		t.Errorf("empty: got %+v, %v", p, err)
	}
	if _, err := parseZomboidPlayers("Unknown command"); err == nil {
		t.Error("nonsense parsed")
	}
}

func TestComposeConsoleAndCommand(t *testing.T) {
	d := &Deployer{}
	a := terrariaAdapter{}
	v, err := checkValues(allFields(a), map[string]string{"name": "Dig"})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := a.Build(v)
	srv := Server{ID: "dig", Name: "Dig", Game: GameTerraria, Container: "dig", Managed: &Managed{App: "dig", Storage: "/DATA/AppData/dig"}}
	out, err := d.compose(a.Info(), srv, v, b)
	if err != nil {
		t.Fatal(err)
	}
	var c struct {
		Services map[string]struct {
			Command   []string `json:"command"`
			Tty       bool     `json:"tty"`
			StdinOpen bool     `json:"stdin_open"`
		} `json:"services"`
	}
	if err := json.Unmarshal(out, &c); err != nil {
		t.Fatal(err)
	}
	s := c.Services["dig"]
	if !s.Tty || !s.StdinOpen || len(s.Command) == 0 {
		t.Errorf("service = %+v", s)
	}
}

func TestPrepareFolders(t *testing.T) {
	dir := t.TempDir()
	// Owned by the current user, which any test run may chown to.
	b := Build{Volumes: []Volume{{Sub: "savegame"}}, Owner: &Owner{UID: -1, GID: -1}}
	if err := prepareFolders(dir, b); err != nil {
		t.Fatal(err)
	}
	if err := prepareFolders(dir+"/none", Build{Volumes: b.Volumes}); err != nil { // no owner: nothing made
		t.Fatal(err)
	}
}
