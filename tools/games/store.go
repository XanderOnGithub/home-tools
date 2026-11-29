package games

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/XanderOnGithub/home-tools/internal/jsonfile"
)

// Store holds the server list in memory and writes changes through to
// JSON files under dir (ADR 0002). Safe for concurrent use.
type Store struct {
	dir string

	mu      sync.RWMutex
	servers map[string]Server // by ID
	broken  []BrokenFile      // files that didn't load, by name; fixed by hand + restart
}

// BrokenFile is a server file that didn't load (a typo made by hand, say).
// The server is left out and shown as an error, rather than one stray
// comma keeping every tool in the binary from starting.
type BrokenFile struct {
	File  string `json:"file"`  // "minecraft.json"
	Error string `json:"error"` // what's wrong with it
}

// Open loads every server under dir/servers. A missing folder means none
// configured yet. A file that doesn't load (bad JSON, fails Validate, ID
// not its name) is skipped and listed by Broken; only a folder that can't
// be read fails the open.
func Open(dir string) (*Store, error) {
	folder := filepath.Join(dir, "servers")
	entries, err := os.ReadDir(folder)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	s := &Store{dir: dir, servers: make(map[string]Server, len(entries))}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || strings.HasPrefix(name, ".") || filepath.Ext(name) != ".json" {
			continue
		}
		srv, err := loadServer(filepath.Join(folder, name))
		if err != nil {
			s.broken = append(s.broken, BrokenFile{File: name, Error: err.Error()})
			continue
		}
		s.servers[srv.ID] = srv
	}
	return s, nil
}

// loadServer reads one server file as strictly as jsonfile.LoadDir would.
func loadServer(path string) (Server, error) {
	srv, err := jsonfile.Read[Server](path)
	if err != nil {
		return Server{}, err
	}
	if want := strings.TrimSuffix(filepath.Base(path), ".json"); srv.ID != want {
		return Server{}, fmt.Errorf("load %s: id %q does not match the file name", path, srv.ID)
	}
	if err := srv.Validate(); err != nil {
		return Server{}, fmt.Errorf("load %s: %w", path, err)
	}
	return srv, nil
}

// Broken lists the server files that didn't load at startup.
func (s *Store) Broken() []BrokenFile {
	return append([]BrokenFile{}, s.broken...) // set once in Open, never changed; [] not null
}

// takenByBroken reports whether id is the name of a file that didn't
// load, so nothing overwrites a file someone is still fixing.
func (s *Store) takenByBroken(id string) bool {
	return slices.ContainsFunc(s.broken, func(b BrokenFile) bool {
		return strings.EqualFold(strings.TrimSuffix(b.File, ".json"), id)
	})
}

// Servers returns every server sorted by name, archived included.
func (s *Store) Servers() []Server {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Server, 0, len(s.servers))
	for _, srv := range s.servers {
		out = append(out, srv)
	}
	slices.SortFunc(out, func(a, b Server) int { return strings.Compare(a.Name, b.Name) })
	return out
}

// Server returns the server with id, and whether it exists.
func (s *Store) Server(id string) (Server, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	srv, ok := s.servers[id]
	return srv, ok
}

// SaveServer validates srv and writes it to disk, then to memory.
func (s *Store) SaveServer(srv Server) error {
	if err := srv.Validate(); err != nil {
		return err
	}
	if s.takenByBroken(srv.ID) {
		return fmt.Errorf("%w: servers/%s.json didn't load; fix or remove it first", ErrInvalid, srv.ID)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := jsonfile.Write(filepath.Join(s.dir, "servers", srv.ID+".json"), srv); err != nil {
		return err
	}
	s.servers[srv.ID] = srv
	return nil
}
