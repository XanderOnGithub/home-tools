package games

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/XanderOnGithub/home-tools/internal/httpx"
)

// Changing a Minecraft server's plugins, mods, datapacks and resource
// pack (decision #70). Every change: one at a time, backed up first
// (backup.go), written atomically, audited, and applied on the next
// restart (never restarted from here).

const maxDependencyDepth = 3

// searchKinds are what the Add page searches.
var searchKinds = []string{"plugin", "mod", "datapack", "resourcepack"}

type searchHit struct {
	MRHit
	Installed bool `json:"installed"`
}

// getContentSearch searches Modrinth for things this server can run:
// GET ?kind=plugin&q=essentials&offset=0.
func (h *handlers) getContentSearch(w http.ResponseWriter, r *http.Request) {
	srv, dir, ok := h.mcServer(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	kind := q.Get("kind")
	p := detectPlatform(srv, dir)
	if !slices.Contains(searchKinds, kind) || (kind == "plugin" || kind == "mod") && p.Kind != kind {
		httpx.WriteError(w, http.StatusBadRequest, fmt.Sprintf("this server (%s) can't use %ss", p.Software, kind))
		return
	}
	offset, _ := strconv.Atoi(q.Get("offset"))
	offset = max(0, min(offset, 10_000))
	query := strings.TrimSpace(q.Get("q"))
	if len(query) > 100 {
		query = query[:100]
	}
	facets := [][]string{}
	switch kind {
	case "plugin", "mod":
		var any []string
		for _, l := range p.Loaders {
			any = append(any, "categories:"+l)
		}
		facets = append(facets, any)
		if kind == "mod" {
			facets = append(facets, []string{"project_type:mod"})
		}
	case "datapack":
		facets = append(facets, []string{"categories:datapack"})
	case "resourcepack":
		facets = append(facets, []string{"project_type:resourcepack"})
	}
	if p.Version != "" {
		facets = append(facets, []string{"versions:" + p.Version})
	}
	hits, total, err := h.modrinth.Search(r.Context(), query, facets, offset, 20)
	if err != nil {
		h.log.Warn("modrinth search", "server", srv.ID, "err", err)
		httpx.WriteError(w, http.StatusBadGateway, "couldn't reach Modrinth; try again in a moment")
		return
	}
	installed := h.installedProjects(r.Context(), srv, dir, p)
	out := make([]searchHit, len(hits))
	for i, hit := range hits {
		out[i] = searchHit{MRHit: hit, Installed: installed[hit.ProjectID]}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"hits": out, "total": total, "platform": p})
}

// installedProjects is the Modrinth projects already on the server (best
// effort: an empty answer only loses the "Installed" marks).
func (h *handlers) installedProjects(ctx context.Context, srv Server, dir string, p platform) map[string]bool {
	out := map[string]bool{}
	files, _ := h.installedFiles(ctx, dir, p)
	for _, f := range files {
		if f.projectID != "" {
			out[f.projectID] = true
		}
	}
	if props, err := readProperties(dir); err == nil {
		if id := h.modrinth.cdnProject(unescapeProperty(props["resource-pack"])); id != "" {
			out[id] = true
		}
	}
	return out
}

type installedFile struct {
	kind, path, sha1, projectID, versionID string
}

// installedFiles lists every plugin/mod/datapack with its Modrinth
// project (when Modrinth knows it).
func (h *handlers) installedFiles(ctx context.Context, dir string, p platform) ([]installedFile, error) {
	var out []installedFile
	for _, kind := range []string{p.Kind, "datapack"} {
		if kind == "" {
			continue
		}
		folder, ext, err := contentDir(dir, p, kind)
		if err != nil {
			continue
		}
		items, err := listContent(folder, ext, kind)
		if err != nil {
			return nil, err
		}
		for _, it := range items {
			path := filepath.Join(folder, it.File)
			info, err := os.Stat(path)
			if err != nil {
				continue
			}
			sum, err := h.content.fileSHA1(path, info)
			if err != nil {
				continue
			}
			out = append(out, installedFile{kind: kind, path: path, sha1: sum})
		}
	}
	sums := make([]string, len(out))
	for i, f := range out {
		sums[i] = f.sha1
	}
	versions, err := h.modrinth.ByHashes(ctx, sums)
	if err != nil {
		return out, err
	}
	for i, f := range out {
		if v, ok := versions[f.sha1]; ok {
			out[i].projectID, out[i].versionID = v.ProjectID, v.ID
		}
	}
	return out, nil
}

type changeResult struct {
	Changed []string `json:"changed"` // what happened, for people: "Added EssentialsX 2.21.0"
	Backup  string   `json:"backup,omitempty"`
	// RestartNeeded is always true for files: the game loads them at start.
	RestartNeeded bool `json:"restart_needed"`
}

// postContent installs a project: {"kind": "plugin", "project": "<id or slug>"}.
// The newest release for this server's version and loader is picked, and
// its required dependencies come along. A file of the same project that's
// already there is replaced (and backed up).
func (h *handlers) postContent(w http.ResponseWriter, r *http.Request) {
	srv, dir, ok := h.mcServer(w, r)
	if !ok {
		return
	}
	var body struct {
		Kind    string `json:"kind"`
		Project string `json:"project"`
		Version string `json:"version"` // optional: this exact version ID (updates)
	}
	if err := httpx.DecodeJSON(w, r, &body); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if !slices.Contains(searchKinds, body.Kind) || !modrinthID.MatchString(body.Project) || body.Version != "" && !modrinthID.MatchString(body.Version) {
		httpx.WriteError(w, http.StatusBadRequest, "need a kind (plugin, mod, datapack, resourcepack) and a Modrinth project")
		return
	}
	h.change(w, r, srv, dir, func(ctx context.Context, b *backup, p platform) ([]string, error) {
		if body.Kind == "resourcepack" {
			return h.setResourcePack(ctx, b, dir, p, body.Project)
		}
		return h.install(ctx, b, dir, p, body.Kind, body.Project, body.Version, 0, map[string]bool{})
	})
}

var errNoVersion = errors.New("no version for this server")

// install downloads the best version of project into its folder, then its
// required dependencies that aren't there yet.
func (h *handlers) install(ctx context.Context, b *backup, dir string, p platform, kind, project, versionID string, depth int, seen map[string]bool) ([]string, error) {
	if seen[project] || depth > maxDependencyDepth {
		return nil, nil
	}
	seen[project] = true
	folder, ext, err := contentDir(dir, p, kind)
	if err != nil {
		return nil, err
	}
	var gameVersions []string
	if p.Version != "" {
		gameVersions = []string{p.Version}
	}
	versions, err := h.modrinth.Versions(ctx, project, loadersFor(p, kind), gameVersions)
	if err != nil {
		return nil, err
	}
	v, ok := pickVersion(versions, versionID)
	if !ok {
		return nil, fmt.Errorf("%w: %s has no version for %s %s", errNoVersion, project, p.Software, p.Version)
	}
	file, ok := v.primary()
	if !ok {
		return nil, fmt.Errorf("%w: %s %s has no file", errNoVersion, project, v.VersionNumber)
	}
	if err := checkFileName(file.Filename, ext); err != nil {
		return nil, err
	}
	data, err := h.modrinth.Download(ctx, file)
	if err != nil {
		return nil, err
	}
	installed, err := h.installedFiles(ctx, dir, p)
	if err != nil {
		return nil, err
	}
	// The same project's old file goes to the backup (an update).
	verb := "Added"
	for _, f := range installed {
		if f.projectID == v.ProjectID && f.kind == kind {
			if f.versionID == v.ID && filepath.Base(f.path) == file.Filename {
				return []string{"Already has " + file.Filename}, nil
			}
			if err := b.remove(f.path); err != nil {
				return nil, err
			}
			verb = "Updated"
		}
	}
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return nil, err
	}
	target := filepath.Join(folder, file.Filename)
	if err := b.write(target, data); err != nil {
		return nil, err
	}
	changed := []string{verb + " " + file.Filename}
	// Required dependencies not installed yet.
	have := map[string]bool{v.ProjectID: true}
	for _, f := range installed {
		have[f.projectID] = true
	}
	for _, d := range v.Dependencies {
		if d.Type != "required" || d.ProjectID == "" || have[d.ProjectID] {
			continue
		}
		more, err := h.install(ctx, b, dir, p, kind, d.ProjectID, "", depth+1, seen)
		if err != nil {
			return changed, fmt.Errorf("added %s, but its required %s failed: %w", file.Filename, d.ProjectID, err)
		}
		changed = append(changed, more...)
	}
	return changed, nil
}

// pickVersion is the requested version, else the newest release, else the
// newest of any kind (Modrinth lists newest first).
func pickVersion(versions []MRVersion, id string) (MRVersion, bool) {
	if id != "" {
		for _, v := range versions {
			if v.ID == id {
				return v, true
			}
		}
		return MRVersion{}, false
	}
	slices.SortStableFunc(versions, func(a, b MRVersion) int { return b.Published.Compare(a.Published) })
	for _, v := range versions {
		if v.VersionType == "release" {
			return v, true
		}
	}
	if len(versions) > 0 {
		return versions[0], true
	}
	return MRVersion{}, false
}

// setResourcePack points server.properties at a resource pack on
// Modrinth's CDN (with its SHA-1, so players' games can check it).
func (h *handlers) setResourcePack(ctx context.Context, b *backup, dir string, p platform, project string) ([]string, error) {
	var gameVersions []string
	if p.Version != "" {
		gameVersions = []string{p.Version}
	}
	versions, err := h.modrinth.Versions(ctx, project, []string{"minecraft"}, gameVersions)
	if err != nil {
		return nil, err
	}
	v, ok := pickVersion(versions, "")
	if !ok {
		return nil, fmt.Errorf("%w: %s has no version for Minecraft %s", errNoVersion, project, p.Version)
	}
	file, ok := v.primary()
	if !ok || h.modrinth.cdnProject(file.URL) == "" || file.Hashes.SHA1 == "" {
		return nil, fmt.Errorf("%w: %s %s has no usable file", errNoVersion, project, v.VersionNumber)
	}
	if err := editProperties(b, dir, map[string]string{"resource-pack": file.URL, "resource-pack-sha1": file.Hashes.SHA1}); err != nil {
		return nil, err
	}
	return []string{"Resource pack set to " + file.Filename}, nil
}

// postContentUpdate updates one installed file to the newest version for
// this server: {"kind": "plugin", "file": "EssentialsX-2.20.1.jar"}.
func (h *handlers) postContentUpdate(w http.ResponseWriter, r *http.Request) {
	srv, dir, ok := h.mcServer(w, r)
	if !ok {
		return
	}
	var body struct {
		Kind string `json:"kind"`
		File string `json:"file"`
	}
	if err := httpx.DecodeJSON(w, r, &body); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	h.change(w, r, srv, dir, func(ctx context.Context, b *backup, p platform) ([]string, error) {
		folder, ext, err := contentDir(dir, p, body.Kind)
		if err != nil {
			return nil, err
		}
		if err := checkFileName(body.File, ext); err != nil {
			return nil, err
		}
		path := filepath.Join(folder, body.File)
		info, err := os.Stat(path)
		if err != nil {
			return nil, fmt.Errorf("%w: no file %s", ErrInvalid, body.File)
		}
		sum, err := h.content.fileSHA1(path, info)
		if err != nil {
			return nil, err
		}
		if p.Version == "" {
			return nil, fmt.Errorf("%w: Home Tools doesn't know this server's Minecraft version yet (start it once)", ErrInvalid)
		}
		updates, err := h.modrinth.Updates(ctx, []string{sum}, loadersFor(p, body.Kind), []string{p.Version})
		if err != nil {
			return nil, err
		}
		u, ok := updates[sum]
		if !ok {
			return nil, fmt.Errorf("%w: Modrinth has no update for %s", errNoVersion, body.File)
		}
		return h.install(ctx, b, dir, p, body.Kind, u.ProjectID, u.ID, 0, map[string]bool{})
	})
}

// deleteContent removes a file, which means moving it into a backup:
// {"kind": "plugin", "file": "x.jar"}, or {"kind": "resourcepack"}.
func (h *handlers) deleteContent(w http.ResponseWriter, r *http.Request) {
	srv, dir, ok := h.mcServer(w, r)
	if !ok {
		return
	}
	var body struct {
		Kind string `json:"kind"`
		File string `json:"file"`
	}
	if err := httpx.DecodeJSON(w, r, &body); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	h.change(w, r, srv, dir, func(ctx context.Context, b *backup, p platform) ([]string, error) {
		if body.Kind == "resourcepack" {
			if err := editProperties(b, dir, map[string]string{"resource-pack": "", "resource-pack-sha1": ""}); err != nil {
				return nil, err
			}
			return []string{"Resource pack removed"}, nil
		}
		folder, ext, err := contentDir(dir, p, body.Kind)
		if err != nil {
			return nil, err
		}
		if err := checkFileName(body.File, ext); err != nil {
			return nil, err
		}
		path := filepath.Join(folder, body.File)
		if _, err := os.Stat(path); err != nil {
			return nil, fmt.Errorf("%w: no file %s", ErrInvalid, body.File)
		}
		if err := b.remove(path); err != nil {
			return nil, err
		}
		return []string{"Removed " + body.File}, nil
	})
}

// change runs one change to a server's files: one at a time, inside a new
// backup, audited. fn returns what changed, for people.
func (h *handlers) change(w http.ResponseWriter, r *http.Request, srv Server, dir string, fn func(context.Context, *backup, platform) ([]string, error)) {
	if ok, hint := writable(dir); !ok {
		httpx.WriteError(w, http.StatusConflict, hint)
		return
	}
	h.content.mu.Lock()
	defer h.content.mu.Unlock()
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Minute)
	defer cancel()
	b := h.newBackup(srv, dir)
	var p platform
	if srv.Game == GameMinecraft {
		p = detectPlatform(srv, dir)
	}
	changed, err := fn(ctx, b, p)
	saved, berr := b.finish(strings.Join(changed, "; "))
	if berr != nil {
		h.log.Error("backup", "server", srv.ID, "err", berr)
	}
	h.audit().Record("files", srv.ID, err == nil, strings.Join(changed, "; ")+errText(err))
	if len(changed) > 0 || saved != "" {
		h.markChanged(srv.ID)
	}
	if err != nil {
		h.log.Warn("content change", "server", srv.ID, "err", err)
		switch {
		case errors.Is(err, ErrInvalid):
			httpx.WriteError(w, http.StatusBadRequest, strings.TrimPrefix(err.Error(), "invalid: "))
		case errors.Is(err, errNoVersion):
			httpx.WriteError(w, http.StatusConflict, strings.TrimPrefix(err.Error(), errNoVersion.Error()+": "))
		case errors.Is(err, ErrModrinth):
			httpx.WriteError(w, http.StatusBadGateway, "Modrinth didn't work out: "+err.Error())
		case errors.Is(err, ErrThunderstore):
			httpx.WriteError(w, http.StatusBadGateway, "Thunderstore didn't work out: "+strings.TrimPrefix(err.Error(), "thunderstore: "))
		default:
			httpx.WriteError(w, http.StatusInternalServerError, "couldn't change the server's files: "+err.Error())
		}
		return
	}
	httpx.WriteJSON(w, http.StatusOK, changeResult{Changed: changed, Backup: saved, RestartNeeded: true})
}

func errText(err error) string {
	if err == nil {
		return ""
	}
	return " (failed: " + err.Error() + ")"
}

func (h *handlers) markChanged(id string) {
	h.content.hashMu.Lock()
	defer h.content.hashMu.Unlock()
	if h.content.changed == nil {
		h.content.changed = map[string]time.Time{}
	}
	h.content.changed[id] = time.Now()
}

// restartNeeded: Home Tools changed files after the server last started.
func (h *handlers) restartNeeded(ctx context.Context, srv Server) bool {
	h.content.hashMu.Lock()
	at, ok := h.content.changed[srv.ID]
	h.content.hashMu.Unlock()
	if !ok {
		return false
	}
	st, err := h.inspect(ctx, srv)
	if err != nil || !st.Running {
		return false // stopped: it all applies on the next start anyway
	}
	return st.StartedAt.Before(at)
}
