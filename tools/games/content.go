package games

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/XanderOnGithub/home-tools/internal/httpx"
)

// Plugins, mods, datapacks and the resource pack of a Minecraft server
// (decision #70), from Modrinth. Safety rules (Xander: the live server
// must not break):
//   - Files are only written in three places: the plugins or mods folder,
//     the world's datapacks folder, and server.properties.
//   - Anything replaced or removed is first copied to
//     <data>/games/backups/<server>/<time>-<what>/, and a backup can be
//     put back (undo). Nothing is ever deleted outright.
//   - Downloads come only from Modrinth's CDN and must match Modrinth's
//     SHA-512; files are written atomically (temp, fsync, rename).
//   - Nothing restarts: changes apply on the next restart, which the page
//     offers as a separate, confirmed step.

// contentItem is one installed file.
type contentItem struct {
	File    string         `json:"file"` // name in its folder
	Kind    string         `json:"kind"` // plugin | mod | datapack
	Size    int64          `json:"size"`
	Project *MRProject     `json:"project,omitempty"` // nil = not from Modrinth (or Modrinth unreachable)
	Version string         `json:"version,omitempty"` // Modrinth's version number
	Update  *contentUpdate `json:"update,omitempty"`  // a newer version for this server
}

type contentUpdate struct {
	VersionID string `json:"version_id"`
	Version   string `json:"version"`
}

type resourcePack struct {
	URL     string     `json:"url"`
	Project *MRProject `json:"project,omitempty"`
	Version string     `json:"version,omitempty"`
}

// contentView is GET /api/servers/{id}/content.
type contentView struct {
	Platform      platform      `json:"platform"`
	Files         bool          `json:"files"` // the folder is readable here
	FilesHint     string        `json:"files_hint,omitempty"`
	Writable      bool          `json:"writable"` // Home Tools may change it
	WritableHint  string        `json:"writable_hint,omitempty"`
	Items         []contentItem `json:"items"`
	ResourcePack  *resourcePack `json:"resource_pack,omitempty"`
	ModrinthError string        `json:"modrinth_error,omitempty"`
	// RestartNeeded: something changed since the server started.
	RestartNeeded bool `json:"restart_needed"`
}

// contentState is shared by the content and properties handlers.
type contentState struct {
	mu      sync.Mutex           // one change at a time (household traffic)
	changed map[string]time.Time // server ID → last change by Home Tools

	hashMu sync.Mutex
	hashes map[string]hashEntry // path → SHA-1, while size and time match
}

type hashEntry struct {
	size int64
	mod  time.Time
	sha1 string
}

// fileSHA1 hashes a file, remembering the answer until it changes.
func (c *contentState) fileSHA1(path string, info fs.FileInfo) (string, error) {
	c.hashMu.Lock()
	e, ok := c.hashes[path]
	c.hashMu.Unlock()
	if ok && e.size == info.Size() && e.mod.Equal(info.ModTime()) {
		return e.sha1, nil
	}
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha1.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	sum := hex.EncodeToString(h.Sum(nil))
	c.hashMu.Lock()
	if c.hashes == nil {
		c.hashes = map[string]hashEntry{}
	}
	c.hashes[path] = hashEntry{info.Size(), info.ModTime(), sum}
	c.hashMu.Unlock()
	return sum, nil
}

// safeFile is a file name Home Tools will write or remove: one plain name
// (no folders, no hidden files) with the right extension.
var safeFile = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._+\-()\[\] ]{0,150}$`)

func checkFileName(name, ext string) error {
	if !safeFile.MatchString(name) || filepath.Base(name) != name || !strings.HasSuffix(strings.ToLower(name), ext) {
		return fmt.Errorf("%w: not a usable file name %q", ErrInvalid, name)
	}
	return nil
}

// contentDirs are the folders for each kind, inside the server's folder.
func contentDir(dir string, p platform, kind string) (string, string, error) {
	switch kind {
	case "plugin", "mod":
		if p.Kind != kind {
			return "", "", fmt.Errorf("%w: this server runs %s, which has no %ss", ErrInvalid, p.Software, kind)
		}
		return filepath.Join(dir, p.Folder), ".jar", nil
	case "datapack":
		return filepath.Join(dir, levelName(dir), "datapacks"), ".zip", nil
	}
	return "", "", fmt.Errorf("%w: unknown kind %q", ErrInvalid, kind)
}

// levelName is the world folder (server.properties level-name, "world").
func levelName(dir string) string {
	props, err := readProperties(dir)
	if n := props["level-name"]; err == nil && n != "" && filepath.Base(n) == n && n != "." && n != ".." {
		return n
	}
	return "world"
}

// writable says whether Home Tools can write in dir (a read-only mount
// can't), with a hint for people when it can't.
func writable(dir string) (bool, string) {
	f, err := os.CreateTemp(dir, ".home-tools-check-*")
	if err != nil {
		return false, "Home Tools can only read this server's folder. Make its mount in the Home Tools app read-write to add or remove things here."
	}
	name := f.Name()
	f.Close()
	os.Remove(name)
	return true, ""
}

// listContent lists installed files of one kind, without Modrinth info.
func listContent(dir, ext, kind string) ([]contentItem, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return []contentItem{}, nil
	}
	if err != nil {
		return nil, err
	}
	out := []contentItem{}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ext) || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		out = append(out, contentItem{File: e.Name(), Kind: kind, Size: info.Size()})
	}
	return out, nil
}

// mcServer looks up a Minecraft server with a readable folder, answering
// the error itself otherwise.
func (h *handlers) mcServer(w http.ResponseWriter, r *http.Request) (Server, string, bool) {
	srv, ok := h.server(w, r)
	if !ok {
		return Server{}, "", false
	}
	if srv.Game != GameMinecraft {
		httpx.WriteError(w, http.StatusNotFound, "only Minecraft servers have plugins and settings here")
		return Server{}, "", false
	}
	dir, hint := mcFiles(srv)
	if dir == "" {
		httpx.WriteError(w, http.StatusConflict, hint)
		return Server{}, "", false
	}
	return srv, dir, true
}

// filesServer looks up a server of any game with a readable folder (its
// change history works the same for every game), answering the error
// itself when there's none.
func (h *handlers) filesServer(w http.ResponseWriter, r *http.Request) (Server, string, bool) {
	srv, ok := h.server(w, r)
	if !ok {
		return Server{}, "", false
	}
	var dir, hint string
	switch srv.Game {
	case GameMinecraft:
		dir, hint = mcFiles(srv)
	case GameValheim:
		dir, hint = valheimFiles(srv)
	}
	if dir == "" {
		httpx.WriteError(w, http.StatusConflict, hint)
		return Server{}, "", false
	}
	return srv, dir, true
}

// getContent lists what's installed, matched to Modrinth by hash, with
// updates for this server's version and loader.
func (h *handlers) getContent(w http.ResponseWriter, r *http.Request) {
	srv, ok := h.server(w, r)
	if !ok {
		return
	}
	if srv.Game != GameMinecraft {
		httpx.WriteError(w, http.StatusNotFound, "only Minecraft servers have plugins here")
		return
	}
	var v contentView
	dir, hint := mcFiles(srv)
	v.Files, v.FilesHint = dir != "", hint
	v.Items = []contentItem{}
	if dir == "" {
		httpx.WriteJSON(w, http.StatusOK, v)
		return
	}
	v.Platform = detectPlatform(srv, dir)
	v.Writable, v.WritableHint = writable(dir)
	v.RestartNeeded = h.restartNeeded(r.Context(), srv)

	var found []*foundFile
	kinds := []string{"datapack"}
	if v.Platform.Kind != "" {
		kinds = append([]string{v.Platform.Kind}, kinds...)
	}
	for _, kind := range kinds {
		folder, ext, err := contentDir(dir, v.Platform, kind)
		if err != nil {
			continue
		}
		items, err := listContent(folder, ext, kind)
		if err != nil {
			h.log.Warn("list content", "server", srv.ID, "err", err)
			continue
		}
		for _, it := range items {
			path := filepath.Join(folder, it.File)
			info, err := os.Stat(path)
			if err != nil {
				continue
			}
			sum, err := h.content.fileSHA1(path, info)
			if err != nil {
				h.log.Warn("hash content", "file", path, "err", err)
				continue
			}
			found = append(found, &foundFile{item: it, sha1: sum, loaders: loadersFor(v.Platform, kind)})
		}
	}
	if props, err := readProperties(dir); err == nil && props["resource-pack"] != "" {
		v.ResourcePack = &resourcePack{URL: unescapeProperty(props["resource-pack"])}
	}
	if h.modrinth != nil && (len(found) > 0 || v.ResourcePack != nil) {
		ctx, cancel := context.WithTimeout(r.Context(), modrinthTimeout)
		defer cancel()
		if err := h.matchModrinth(ctx, v.Platform, found, v.ResourcePack); err != nil {
			h.log.Warn("modrinth lookup", "server", srv.ID, "err", err)
			v.ModrinthError = "Couldn't reach Modrinth to name these files and check for updates."
		}
	}
	for _, f := range found {
		v.Items = append(v.Items, f.item)
	}
	slices.SortFunc(v.Items, func(a, b contentItem) int {
		return strings.Compare(strings.ToLower(itemTitle(a)), strings.ToLower(itemTitle(b)))
	})
	httpx.WriteJSON(w, http.StatusOK, v)
}

type foundFile struct {
	item    contentItem
	sha1    string
	loaders []string
}

func itemTitle(it contentItem) string {
	if it.Project != nil {
		return it.Project.Title
	}
	return it.File
}

// loadersFor is the Modrinth loaders to match a kind with on this server.
func loadersFor(p platform, kind string) []string {
	switch kind {
	case "datapack":
		return []string{"datapack"}
	case "resourcepack":
		return []string{"minecraft"}
	}
	return p.Loaders
}

// matchModrinth names files by their hash, and finds updates for this
// server's version. Files Modrinth doesn't know stay as plain files.
func (h *handlers) matchModrinth(ctx context.Context, p platform, files []*foundFile, pack *resourcePack) error {
	sums := make([]string, 0, len(files))
	for _, f := range files {
		sums = append(sums, f.sha1)
	}
	versions, err := h.modrinth.ByHashes(ctx, sums)
	if err != nil {
		return err
	}
	ids := []string{}
	for _, v := range versions {
		if !slices.Contains(ids, v.ProjectID) {
			ids = append(ids, v.ProjectID)
		}
	}
	// The resource pack is a Modrinth CDN link: its project ID is in the path.
	if pack != nil {
		if id := h.modrinth.cdnProject(pack.URL); id != "" && !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	projects, err := h.modrinth.Projects(ctx, ids)
	if err != nil {
		return err
	}
	byID := map[string]*MRProject{}
	for i := range projects {
		byID[projects[i].ID] = &projects[i]
	}
	if pack != nil {
		pack.Project = byID[h.modrinth.cdnProject(pack.URL)]
	}
	// Updates, asked per kind (each kind has its own loaders).
	updates := map[string]MRVersion{}
	if p.Version != "" {
		byLoaders := map[string][]string{}
		for _, f := range files {
			if _, ok := versions[f.sha1]; ok {
				key := strings.Join(f.loaders, ",")
				byLoaders[key] = append(byLoaders[key], f.sha1)
			}
		}
		for key, list := range byLoaders {
			u, err := h.modrinth.Updates(ctx, list, strings.Split(key, ","), []string{p.Version})
			if err != nil {
				return err
			}
			for k, v := range u {
				updates[k] = v
			}
		}
	}
	for _, f := range files {
		v, ok := versions[f.sha1]
		if !ok {
			continue
		}
		f.item.Project = byID[v.ProjectID]
		f.item.Version = v.VersionNumber
		if u, ok := updates[f.sha1]; ok && u.ID != v.ID && u.Published.After(v.Published) {
			f.item.Update = &contentUpdate{VersionID: u.ID, Version: u.VersionNumber}
		}
	}
	return nil
}

// cdnProject is the project ID in a Modrinth CDN link
// (https://cdn.modrinth.com/data/<project>/versions/…), or "".
func (m *Modrinth) cdnProject(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host != m.cdn || !strings.HasPrefix(u.Path, "/data/") {
		return ""
	}
	id, _, _ := strings.Cut(strings.TrimPrefix(u.Path, "/data/"), "/")
	if !modrinthID.MatchString(id) {
		return ""
	}
	return id
}

// modrinthID is a Modrinth project or version ID, or a project slug.
var modrinthID = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}$`)

// getModrinthIcon answers a project icon from Modrinth's CDN, so the page
// shows icons without the browser calling a third party: ?u=<icon_url>.
func (h *handlers) getModrinthIcon(w http.ResponseWriter, r *http.Request) {
	body, mime, err := h.modrinth.Icon(r.Context(), r.URL.Query().Get("u"))
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "no icon")
		return
	}
	w.Header().Set("Content-Type", mime)
	w.Header().Set("Cache-Control", "public, max-age=86400")
	// An SVG could carry script; served as an image from here it can't run,
	// and this stops it being opened as a page.
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; sandbox")
	w.Write(body)
}
