package games

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/XanderOnGithub/home-tools/internal/httpx"
)

// Valheim mods (phase 3): BepInEx plugins from Thunderstore, in the
// image's config folder: <config>/bepinex/plugins/<Owner-Name>/ (laid out
// the way r2modman does it), patchers under bepinex/patchers/<Owner-Name>/,
// default configs under bepinex/config/ (never over an existing one). A
// manifest.json in each package folder says what's installed. Loose DLLs
// someone copied in by hand are listed but left alone. Every change goes
// through change: backup first, audit, no restart.

const (
	maxZipEntries = 5000
	maxUnzipped   = 512 << 20
	modDepth      = 3 // dependencies of dependencies of dependencies
)

type modItem struct {
	FullName string     `json:"full_name,omitempty"` // "" = a loose file
	File     string     `json:"file"`                // folder or file name in bepinex/plugins
	Version  string     `json:"version,omitempty"`
	Size     int64      `json:"size"`
	Package  *TSPackage `json:"package,omitempty"`   // when Thunderstore knows it
	Update   string     `json:"update,omitempty"`    // a newer version on Thunderstore
	Needed   []string   `json:"needed_by,omitempty"` // installed mods that depend on it
}

type modsView struct {
	Enabled       bool      `json:"enabled"` // bepinex folder exists (the image made it: BEPINEX=true)
	Writable      bool      `json:"writable"`
	WritableHint  string    `json:"writable_hint,omitempty"`
	Items         []modItem `json:"items"`
	StoreError    string    `json:"store_error,omitempty"`
	RestartNeeded bool      `json:"restart_needed"`
}

// tsManifest is a package's manifest.json.
type tsManifest struct {
	Name         string   `json:"name"`
	Version      string   `json:"version_number"`
	Dependencies []string `json:"dependencies"`
}

// valheimServer looks up a Valheim server with a readable config folder.
func (h *handlers) valheimServer(w http.ResponseWriter, r *http.Request) (Server, string, bool) {
	srv, dir, ok := h.filesServer(w, r)
	if ok && srv.Game != GameValheim {
		httpx.WriteError(w, http.StatusNotFound, "not a Valheim server")
		return Server{}, "", false
	}
	return srv, dir, ok
}

func pluginsDir(dir string) string { return filepath.Join(dir, "bepinex", "plugins") }

// installedMods reads bepinex/plugins.
func installedMods(dir string) []modItem {
	out := []modItem{}
	entries, err := os.ReadDir(pluginsDir(dir))
	if err != nil {
		return out
	}
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		full := filepath.Join(pluginsDir(dir), name)
		if !e.IsDir() {
			if strings.EqualFold(filepath.Ext(name), ".dll") {
				info, _ := e.Info()
				out = append(out, modItem{File: name, Size: sizeOf(info)})
			}
			continue
		}
		item := modItem{File: name, Size: dirSize(full)}
		var m tsManifest
		if raw, err := os.ReadFile(filepath.Join(full, "manifest.json")); err == nil && json.Unmarshal(bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf")), &m) == nil && tsPackageName.MatchString(name) {
			item.FullName, item.Version = name, m.Version
		}
		out = append(out, item)
	}
	return out
}

func sizeOf(info fs.FileInfo) int64 {
	if info == nil {
		return 0
	}
	return info.Size()
}

func dirSize(dir string) int64 {
	var n int64
	filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			info, _ := d.Info()
			n += sizeOf(info)
		}
		return nil
	})
	return n
}

// getMods lists installed mods, matched to Thunderstore, with updates.
func (h *handlers) getMods(w http.ResponseWriter, r *http.Request) {
	srv, dir, ok := h.valheimServer(w, r)
	if !ok {
		return
	}
	v := modsView{Items: installedMods(dir)}
	if info, err := os.Stat(filepath.Join(dir, "bepinex")); err == nil && info.IsDir() {
		v.Enabled = true
	}
	v.Writable, v.WritableHint = writable(dir)
	v.RestartNeeded = h.restartNeeded(r.Context(), srv)

	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	deps := map[string][]string{} // full name → installed mods needing it
	for i := range v.Items {
		it := &v.Items[i]
		if it.FullName == "" {
			continue
		}
		p, found, err := h.thunderstore.Package(ctx, it.FullName)
		if err != nil {
			v.StoreError = "Thunderstore didn't answer, so updates can't be checked right now."
			break
		}
		if !found {
			continue
		}
		it.Package = &p
		if newerVersion(p.Version, it.Version) {
			it.Update = p.Version
		}
		for _, d := range p.Dependencies {
			if name, _, ok := tsDependency(d); ok {
				deps[name] = append(deps[name], p.Name)
			}
		}
	}
	for i := range v.Items {
		v.Items[i].Needed = deps[v.Items[i].FullName]
	}
	httpx.WriteJSON(w, http.StatusOK, v)
}

// newerVersion reports whether a ("1.10.0") is newer than b ("1.9.2").
func newerVersion(a, b string) bool {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := range max(len(pa), len(pb)) {
		var x, y int
		if i < len(pa) {
			x, _ = strconv.Atoi(pa[i])
		}
		if i < len(pb) {
			y, _ = strconv.Atoi(pb[i])
		}
		if x != y {
			return x > y
		}
	}
	return false
}

type modHit struct {
	TSPackage
	Installed bool `json:"installed"`
}

// getModSearch searches Thunderstore's Valheim mods.
func (h *handlers) getModSearch(w http.ResponseWriter, r *http.Request) {
	_, dir, ok := h.valheimServer(w, r)
	if !ok {
		return
	}
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	hits, total, err := h.thunderstore.Search(ctx, r.URL.Query().Get("q"), max(offset, 0), 24)
	if err != nil {
		h.log.Warn("thunderstore search", "err", err)
		httpx.WriteError(w, http.StatusBadGateway, "Thunderstore didn't answer: "+strings.TrimPrefix(err.Error(), "thunderstore: "))
		return
	}
	have := map[string]bool{}
	for _, it := range installedMods(dir) {
		have[it.FullName] = true
	}
	out := make([]modHit, len(hits))
	for i, p := range hits {
		out[i] = modHit{p, have[p.FullName]}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"hits": out, "total": total})
}

// postMod installs {package} (with what it needs) or, for one already
// there, updates it.
func (h *handlers) postMod(w http.ResponseWriter, r *http.Request) {
	srv, dir, ok := h.valheimServer(w, r)
	if !ok {
		return
	}
	var req struct {
		Package string `json:"package"`
	}
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		return
	}
	if !tsPackageName.MatchString(req.Package) || tsBuiltIn[req.Package] {
		httpx.WriteError(w, http.StatusBadRequest, "not a Thunderstore package name (Owner-Name)")
		return
	}
	h.change(w, r, srv, dir, func(ctx context.Context, b *backup, _ platform) ([]string, error) {
		var done []string
		seen := map[string]bool{}
		installed := map[string]bool{}
		for _, it := range installedMods(dir) {
			installed[it.FullName] = true
		}
		var add func(name string, depth int, wanted bool) error
		add = func(name string, depth int, wanted bool) error {
			if seen[name] || tsBuiltIn[name] || depth > modDepth {
				return nil
			}
			seen[name] = true
			if installed[name] && !wanted {
				return nil // a dependency that's already there
			}
			p, found, err := h.thunderstore.Package(ctx, name)
			if err != nil {
				return err
			}
			if !found {
				return fmt.Errorf("%w: %s isn't on Thunderstore", ErrInvalid, name)
			}
			for _, d := range p.Dependencies {
				if dep, _, ok := tsDependency(d); ok {
					if err := add(dep, depth+1, false); err != nil {
						return err
					}
				}
			}
			if err := h.installMod(ctx, b, dir, p); err != nil {
				return err
			}
			verb := "Added"
			if installed[name] {
				verb = "Updated"
			}
			done = append(done, fmt.Sprintf("%s %s %s", verb, p.Name, p.Version))
			return nil
		}
		err := add(req.Package, 0, true)
		return done, err
	})
}

// installMod replaces p's folders with its zip's contents.
func (h *handlers) installMod(ctx context.Context, b *backup, dir string, p TSPackage) error {
	body, err := h.thunderstore.Download(ctx, p)
	if err != nil {
		return err
	}
	zr, err := zip.NewReader(bytes.NewReader(body), int64(len(body)))
	if err != nil {
		return fmt.Errorf("%w: %s isn't a zip", ErrThunderstore, p.FullName)
	}
	if len(zr.File) > maxZipEntries {
		return fmt.Errorf("%w: %s has too many files", ErrThunderstore, p.FullName)
	}
	// Plan every file first, so a bad zip changes nothing.
	type file struct {
		to      string
		zf      *zip.File
		keepOld bool // a config: never written over
	}
	var plan []file
	var total uint64
	bep := filepath.Join(dir, "bepinex")
	for _, zf := range zr.File {
		if zf.FileInfo().IsDir() {
			continue
		}
		total += zf.UncompressedSize64
		if total > maxUnzipped {
			return fmt.Errorf("%w: %s is too big unpacked", ErrThunderstore, p.FullName)
		}
		name := path.Clean(strings.ReplaceAll(zf.Name, `\`, "/"))
		if path.IsAbs(name) || name == "." || strings.HasPrefix(name, "../") || name == ".." {
			return fmt.Errorf("%w: %s has a file outside its folder (%s)", ErrThunderstore, p.FullName, zf.Name)
		}
		parts := strings.Split(name, "/")
		if strings.EqualFold(parts[0], "BepInEx") && len(parts) > 1 { // packs that ship BepInEx/plugins/…
			parts = parts[1:]
		}
		var to string
		keep := false
		switch strings.ToLower(parts[0]) {
		case "plugins":
			to = filepath.Join(bep, "plugins", p.FullName, filepath.Join(parts[1:]...))
		case "patchers":
			to = filepath.Join(bep, "patchers", p.FullName, filepath.Join(parts[1:]...))
		case "config":
			to, keep = filepath.Join(bep, "config", filepath.Join(parts[1:]...)), true
		default:
			to = filepath.Join(bep, "plugins", p.FullName, filepath.Join(parts...))
		}
		plan = append(plan, file{to, zf, keep})
	}
	// Out with the old version (backed up), then in with the new.
	for _, sub := range []string{"plugins", "patchers"} {
		if err := removeTree(b, filepath.Join(bep, sub, p.FullName)); err != nil {
			return err
		}
	}
	for _, f := range plan {
		if f.keepOld {
			if _, err := os.Stat(f.to); err == nil {
				continue
			}
		}
		rc, err := f.zf.Open()
		if err != nil {
			return err
		}
		data, err := io.ReadAll(io.LimitReader(rc, maxUnzipped))
		rc.Close()
		if err != nil {
			return fmt.Errorf("%w: unpacking %s: %v", ErrThunderstore, p.FullName, err)
		}
		if err := b.write(f.to, data); err != nil {
			return err
		}
	}
	h.log.Info("valheim mod", "package", p.FullName, "version", p.Version, "files", len(plan))
	return nil
}

// removeTree removes every file under root (each backed up) and then the
// empty folders.
func removeTree(b *backup, root string) error {
	var files []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			files = append(files, p)
		}
		return nil
	})
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, f := range files {
		if err := b.remove(f); err != nil {
			return err
		}
	}
	removeEmptyDirs(root)
	return nil
}

// removeEmptyDirs deletes root and the folders under it that are empty.
func removeEmptyDirs(root string) {
	var dirs []string
	filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err == nil && d.IsDir() {
			dirs = append(dirs, p)
		}
		return nil
	})
	slices.Reverse(dirs) // deepest first
	for _, d := range dirs {
		os.Remove(d) // fails, harmlessly, when not empty
	}
}

// deleteMod removes an installed mod: {file} is its folder (or a loose
// DLL) in bepinex/plugins. Its patchers go too; its configs stay.
func (h *handlers) deleteMod(w http.ResponseWriter, r *http.Request) {
	srv, dir, ok := h.valheimServer(w, r)
	if !ok {
		return
	}
	var req struct {
		File string `json:"file"`
	}
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		return
	}
	if !safeFile.MatchString(req.File) && !tsPackageName.MatchString(req.File) {
		httpx.WriteError(w, http.StatusBadRequest, "not a mod in this server's plugins folder")
		return
	}
	target := filepath.Join(pluginsDir(dir), req.File)
	info, err := os.Stat(target)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "that mod isn't installed")
		return
	}
	h.change(w, r, srv, dir, func(_ context.Context, b *backup, _ platform) ([]string, error) {
		if !info.IsDir() {
			return []string{"Removed " + req.File}, b.remove(target)
		}
		if err := removeTree(b, target); err != nil {
			return nil, err
		}
		if tsPackageName.MatchString(req.File) {
			if err := removeTree(b, filepath.Join(dir, "bepinex", "patchers", req.File)); err != nil {
				return nil, err
			}
		}
		_, name, _ := strings.Cut(req.File, "-")
		if name == "" {
			name = req.File
		}
		return []string{"Removed " + name}, nil
	})
}

// getThunderstoreIcon proxies a package icon.
func (h *handlers) getThunderstoreIcon(w http.ResponseWriter, r *http.Request) {
	body, mime, err := h.thunderstore.Icon(r.Context(), r.URL.Query().Get("u"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", mime)
	w.Header().Set("Cache-Control", "public, max-age=86400")
	w.Write(body)
}
