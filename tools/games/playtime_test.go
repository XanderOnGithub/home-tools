package games

import (
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func writeGz(t *testing.T, path, text string) {
	t.Helper()
	var b bytes.Buffer
	z := gzip.NewWriter(&b)
	z.Write([]byte(text))
	z.Close()
	if err := os.WriteFile(path, b.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestPlaytimeFromSavedLogs(t *testing.T) {
	dir := t.TempDir()
	// The container's clock is UTC-5; our "now" is 2026-12-02 03:00 UTC
	// (= Dec 1, 22:00 in the container).
	writeGz(t, filepath.Join(dir, "2026-11-30-1.log.gz"), `[17:59:00] [Server thread/INFO]: Starting minecraft server version 1.21.4
[18:00:00] [Server thread/INFO]: Steve joined the game
[19:00:00] [Server thread/INFO]: Alex joined the game
[20:00:00] [Server thread/INFO]: Steve left the game
[23:30:00] [Server thread/INFO]: <Alex> Steve joined the game
[00:30:00] [Server thread/INFO]: Alex left the game
`)
	// A crash: Steve never left, the next start ends his session.
	writeGz(t, filepath.Join(dir, "2026-12-01-1.log.gz"), `[10:00:00] [Server thread/INFO]: Steve joined the game
[10:30:00] [Server thread/INFO]: Steve lost connection: Timed out
`)
	writeGz(t, filepath.Join(dir, "2026-10-01-1.log.gz"), `[10:00:00] [Server thread/INFO]: Old joined the game
[11:00:00] [Server thread/INFO]: Old left the game
`)
	latest := filepath.Join(dir, "latest.log")
	os.WriteFile(latest, []byte(`[11:00:00] [Server thread/INFO]: Starting minecraft server version 1.21.4
[21:00:00 INFO]: Alex joined the game
[21:59:00 INFO]: Running
`), 0o644)
	written := time.Date(2026, 12, 2, 2, 59, 0, 0, time.UTC) // 21:59 in the container
	os.Chtimes(latest, written, written)

	now := time.Date(2026, 12, 2, 3, 0, 0, 0, time.UTC)
	p, err := readPlaytime(dir, now, 30)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]PlayerTime{}
	for _, pl := range p.Players {
		got[pl.Name] = pl
	}
	if _, ok := got["Old"]; ok {
		t.Error("a log older than the window counted")
	}
	// Alex: Nov 30 19:00 → Dec 1 00:30 (5.5 h) + online since 21:00 (1 h).
	if a := got["Alex"]; a.Seconds != int64((6*time.Hour+30*time.Minute)/time.Second) || !a.Online || a.Sessions != 2 {
		t.Errorf("Alex = %+v", a)
	}
	// Steve: 2 h on Nov 30, then 10:00 → the 11:00 restart.
	if s := got["Steve"]; s.Seconds != int64(3*time.Hour/time.Second) || s.Online {
		t.Errorf("Steve = %+v", s)
	}
	if p.Players[0].Name != "Alex" {
		t.Errorf("most played first: %+v", p.Players)
	}
	// Times come back in real time (UTC+5 from the container's clock).
	if want := time.Date(2026, 12, 1, 16, 0, 0, 0, time.UTC); !got["Steve"].LastSeen.Equal(want) {
		t.Errorf("Steve last seen %v, want %v", got["Steve"].LastSeen, want)
	}
	if len(p.Events) == 0 || p.Events[0].Player != "Alex" || p.Events[0].Kind != "join" {
		t.Errorf("events newest first: %+v", p.Events)
	}
}

func TestPlaytimeNoLogs(t *testing.T) {
	p, err := readPlaytime(filepath.Join(t.TempDir(), "logs"), time.Now(), 30)
	if err != nil || len(p.Players) != 0 {
		t.Fatalf("%+v %v", p, err)
	}
}
