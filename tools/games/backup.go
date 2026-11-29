package games

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/XanderOnGithub/home-tools/internal/httpx"
	"github.com/XanderOnGithub/home-tools/internal/jsonfile"
)

// Backups of a Minecraft server's files (decision #70): before Home Tools
// replaces or removes a file in a server's folder, the file is copied to
// <data>/games/backups/<server>/<id>/files/<path in the folder>, with a
// manifest.json saying what was saved and what was added. Putting a backup
// back (undo) is itself a change with its own backup, so it can be undone
// too. The newest keepBackups per server are kept.

const keepBackups = 30

// backup collects one change's originals. Not safe for concurrent use;
// changes run one at a time (contentState.mu).
type backup struct {
	root  string // <data>/games/backups/<server>
	dir   string // the server's folder
	id    string
	saved []string // folder-relative paths copied before they changed
	added []string // folder-relative paths that didn't exist before
}

type backupManifest struct {
	ID    string    `json:"id"`
	At    time.Time `json:"at"`
	Label string    `json:"label"` // what changed: "Added EssentialsX.jar"
	Saved []string  `json:"saved"`
	Added []string  `json:"added"`
}

var backupID = regexp.MustCompile(`^\d{8}-\d{6}(-\d+)?$`)

func (h *handlers) newBackup(srv Server, dir string) *backup {
	root := filepath.Join(h.store.dir, "backups", srv.ID)
	id := time.Now().Format("20060102-150405")
	for n := 2; ; n++ { // two changes in one second
		if _, err := os.Stat(filepath.Join(root, id)); errors.Is(err, fs.ErrNotExist) {
			break
		}
		id = fmt.Sprintf("%s-%d", time.Now().Format("20060102-150405"), n)
	}
	return &backup{root: root, dir: dir, id: id}
}

// rel is path inside the server's folder, refusing anything outside it.
func (b *backup) rel(path string) (string, error) {
	r, err := filepath.Rel(b.dir, path)
	if err != nil || r == "." || strings.HasPrefix(r, "..") || filepath.IsAbs(r) {
		return "", fmt.Errorf("%w: %s is outside the server's folder", ErrInvalid, path)
	}
	return r, nil
}

// keep copies path's current contents into the backup (once per path),
// or records it as added when there's nothing there yet.
func (b *backup) keep(path string) error {
	r, err := b.rel(path)
	if err != nil {
		return err
	}
	if slices.Contains(b.saved, r) || slices.Contains(b.added, r) {
		return nil
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		b.added = append(b.added, r)
		return nil
	}
	if err != nil {
		return err
	}
	if err := jsonfile.WriteFile(filepath.Join(b.root, b.id, "files", r), data, 0o644); err != nil {
		return fmt.Errorf("backing up %s: %w", r, err)
	}
	b.saved = append(b.saved, r)
	return nil
}

// write replaces path with data, after keeping the original.
func (b *backup) write(path string, data []byte) error {
	if err := b.keep(path); err != nil {
		return err
	}
	perm := os.FileMode(0o644)
	if info, err := os.Stat(path); err == nil {
		perm = info.Mode().Perm()
	}
	return jsonfile.WriteFile(path, data, perm)
}

// remove deletes path from the server's folder, after keeping it.
func (b *backup) remove(path string) error {
	if err := b.keep(path); err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// finish writes the manifest (when anything changed) and drops the oldest
// backups. It answers the backup's ID, or "" when nothing changed.
func (b *backup) finish(label string) (string, error) {
	if len(b.saved) == 0 && len(b.added) == 0 {
		return "", nil
	}
	m := backupManifest{ID: b.id, At: time.Now(), Label: label, Saved: nonNil(b.saved), Added: nonNil(b.added)}
	if err := jsonfile.Write(filepath.Join(b.root, b.id, "manifest.json"), m); err != nil {
		return "", err
	}
	list, err := listBackups(b.root)
	if err == nil && len(list) > keepBackups {
		for _, old := range list[keepBackups:] {
			os.RemoveAll(filepath.Join(b.root, old.ID))
		}
	}
	return b.id, nil
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// listBackups reads every manifest under root, newest first.
func listBackups(root string) ([]backupManifest, error) {
	entries, err := os.ReadDir(root)
	if errors.Is(err, fs.ErrNotExist) {
		return []backupManifest{}, nil
	}
	if err != nil {
		return nil, err
	}
	out := []backupManifest{}
	for _, e := range entries {
		if !e.IsDir() || !backupID.MatchString(e.Name()) {
			continue
		}
		m, err := jsonfile.Read[backupManifest](filepath.Join(root, e.Name(), "manifest.json"))
		if err != nil {
			continue // a change that crashed midway: its files are still there to copy by hand
		}
		out = append(out, m)
	}
	slices.SortFunc(out, func(a, b backupManifest) int { return b.At.Compare(a.At) })
	return out, nil
}

// getBackups lists a server's backups, newest first.
func (h *handlers) getBackups(w http.ResponseWriter, r *http.Request) {
	srv, ok := h.server(w, r)
	if !ok {
		return
	}
	list, err := listBackups(filepath.Join(h.store.dir, "backups", srv.ID))
	if err != nil {
		httpx.ServerError(w, r, h.log, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, list)
}

// postRestore puts a backup back: saved files return, added ones are
// taken out again. Applies on the next restart, like every change.
func (h *handlers) postRestore(w http.ResponseWriter, r *http.Request) {
	srv, dir, ok := h.filesServer(w, r)
	if !ok {
		return
	}
	id := r.PathValue("backup")
	if !backupID.MatchString(id) {
		httpx.WriteError(w, http.StatusNotFound, "no such backup")
		return
	}
	root := filepath.Join(h.store.dir, "backups", srv.ID)
	m, err := jsonfile.Read[backupManifest](filepath.Join(root, id, "manifest.json"))
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "no such backup")
		return
	}
	h.change(w, r, srv, dir, func(_ context.Context, b *backup, _ platform) ([]string, error) {
		for _, rel := range m.Saved {
			data, err := os.ReadFile(filepath.Join(root, id, "files", rel))
			if err != nil {
				return nil, err
			}
			if err := b.write(filepath.Join(dir, rel), data); err != nil {
				return nil, err
			}
		}
		for _, rel := range m.Added {
			if err := b.remove(filepath.Join(dir, rel)); err != nil {
				return nil, err
			}
			// Folders the change made (a mod's) go again once empty.
			for d := filepath.Dir(filepath.Join(dir, rel)); d != dir && strings.HasPrefix(d, dir+string(filepath.Separator)); d = filepath.Dir(d) {
				if os.Remove(d) != nil {
					break
				}
			}
		}
		return []string{"Undid “" + m.Label + "”"}, nil
	})
}
