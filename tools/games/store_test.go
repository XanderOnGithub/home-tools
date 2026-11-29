package games

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A hand-edited file with a typo must not stop Home Tools from starting:
// the server is skipped, listed as broken, and its file is never written over.
func TestOpenSkipsBrokenFiles(t *testing.T) {
	dir := t.TempDir()
	servers := filepath.Join(dir, "servers")
	os.MkdirAll(servers, 0o755)
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(servers, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("ok.json", `{"id":"ok","name":"OK","game":"minecraft","container":"ok"}`)
	write("minecraft.json", `{"id":"minecraft","name":"MC","game":"minecraft","container":"mc",}`) // trailing comma
	write("slash.json", `{"id":"slash","name":"S","game":"minecraft","container":"s","files":"/minecraft/"}`)
	write("other.json", `{"id":"nope","name":"N","game":"minecraft","container":"n"}`)

	s, err := Open(dir)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if got := s.Servers(); len(got) != 1 || got[0].ID != "ok" {
		t.Fatalf("servers = %+v, want only ok", got)
	}
	broken := s.Broken()
	if len(broken) != 3 {
		t.Fatalf("broken = %+v, want 3", broken)
	}
	for _, b := range broken {
		if b.Error == "" || !strings.HasSuffix(b.File, ".json") {
			t.Errorf("broken entry %+v", b)
		}
	}

	before, _ := os.ReadFile(filepath.Join(servers, "minecraft.json"))
	err = s.SaveServer(Server{ID: "minecraft", Name: "MC", Game: GameMinecraft, Container: "mc"})
	if !errors.Is(err, ErrInvalid) {
		t.Fatalf("SaveServer over a broken file: err = %v, want ErrInvalid", err)
	}
	if after, _ := os.ReadFile(filepath.Join(servers, "minecraft.json")); string(after) != string(before) {
		t.Error("the broken file was written over")
	}

	empty, err := Open(t.TempDir())
	if err != nil || empty.Broken() == nil {
		t.Errorf("no folder: err = %v, broken = %v (want [] not nil)", err, empty.Broken())
	}
}
