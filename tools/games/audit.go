package games

import (
	"bufio"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"
)

// Audit is the history of management actions (decision #66): creating and
// removing servers, starting, stopping, restarting and console commands.
// One JSON object per line in games/audit.jsonl, appended and synced, so
// it's plain text the owner can read, and a crash loses at most the line
// being written (a torn last line is skipped when reading).
type Audit struct {
	path string
	log  *slog.Logger
	mu   sync.Mutex
}

// Entry is one line of the audit log.
type Entry struct {
	At     time.Time `json:"at"`
	Action string    `json:"action"` // create, remove, start, stop, restart, command
	Server string    `json:"server"`
	OK     bool      `json:"ok"`
	Detail string    `json:"detail,omitempty"`
}

// NewAudit appends to dir/audit.jsonl. A nil *Audit records nothing.
func NewAudit(dir string, log *slog.Logger) *Audit {
	return &Audit{path: filepath.Join(dir, "audit.jsonl"), log: log}
}

// Record appends one entry. A failed write is logged, never fatal: the
// action itself already happened.
func (a *Audit) Record(action, server string, ok bool, detail string) {
	if a == nil {
		return
	}
	line, _ := json.Marshal(Entry{At: time.Now().UTC(), Action: action, Server: server, OK: ok, Detail: detail})
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.append(append(line, '\n')); err != nil {
		a.log.Error("audit log", "err", err)
	}
}

func (a *Audit) append(line []byte) error {
	if err := os.MkdirAll(filepath.Dir(a.path), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(a.path, os.O_RDWR|os.O_APPEND|os.O_CREATE, 0o644)
	if err != nil {
		return err
	}
	// A crash mid-write leaves a torn last line; start a fresh one so it
	// doesn't swallow this entry too.
	if info, err := f.Stat(); err == nil && info.Size() > 0 {
		last := make([]byte, 1)
		if _, err := f.ReadAt(last, info.Size()-1); err == nil && last[0] != '\n' {
			line = append([]byte{'\n'}, line...)
		}
	}
	if _, err := f.Write(line); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// Recent returns the last n entries for server ("" = every server), newest
// first. The file is read whole: it grows by a line per action, so even
// years of household use stay a few hundred KB (O(lines) per call).
func (a *Audit) Recent(server string, n int) ([]Entry, error) {
	if a == nil {
		return nil, nil
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	f, err := os.Open(a.path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []Entry
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for sc.Scan() {
		var e Entry
		if json.Unmarshal(sc.Bytes(), &e) != nil {
			continue // a torn line from a crash
		}
		if server == "" || e.Server == server {
			out = append(out, e)
		}
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("audit log: %w", err)
	}
	slices.Reverse(out)
	return out[:min(n, len(out))], nil
}
