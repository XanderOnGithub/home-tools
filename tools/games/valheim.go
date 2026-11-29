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
)

// Valheim control (phase 3): the admin, ban and permitted lists, worlds
// and the image's own world backups, all from the server's config folder
// (the Valheim image's /config, mounted into Home Tools like Minecraft's,
// #68). Lists are SteamID64s, one per line; the game reads them at start,
// so changes apply on the next restart. Every change goes through change
// (backup first, audit, never a restart), like Minecraft's add-ons (#70).

// valheimList is one of the game's player lists.
type valheimList struct {
	file   string // in the config folder
	header string // the comment Valheim writes on a new file
	what   string // for messages: "the admin list"
}

var valheimLists = map[string]valheimList{
	"admins":    {"adminlist.txt", "// List admin players ID  ONE per line", "the admin list"},
	"banned":    {"bannedlist.txt", "// List banned players ID  ONE per line", "the ban list"},
	"permitted": {permittedListName, "// List permitted players ID  ONE per line", "the permitted list"},
}

// valheimFiles returns the server's config folder and whether Home Tools
// can see it; when it can't, hint says what to do.
func valheimFiles(srv Server) (dir, hint string) {
	dir = srv.Files
	if dir == "" && srv.Managed != nil {
		dir = filepath.Join(srv.Managed.Storage, "config") // the adapter mounts <storage>/config at /config
	}
	if dir == "" && srv.PermittedList != "" {
		dir = filepath.Dir(srv.PermittedList) // set up for the Discord bot's whitelist (#42)
	}
	if dir == "" {
		return "", "Set files in this server's file to its config folder (the one with adminlist.txt and worlds_local), mounted into Home Tools."
	}
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return "", "Home Tools can't see " + dir + ". Add that folder to the Home Tools app (same path inside)."
	}
	return dir, ""
}

// permittedPath is the permitted list the whitelist routes edit: the one
// set for the bot, else the one in the server's config folder.
func permittedPath(srv Server) string {
	if srv.PermittedList != "" {
		return srv.PermittedList
	}
	if srv.Game != GameValheim {
		return ""
	}
	if dir, _ := valheimFiles(srv); dir != "" {
		return filepath.Join(dir, permittedListName)
	}
	return ""
}

type valheimPerson struct {
	ID   string `json:"id"`
	Name string `json:"name,omitempty"` // Steam name, when Steam answered
}

type vhWorld struct {
	Name     string    `json:"name"`
	Size     int64     `json:"size"`
	Modified time.Time `json:"modified"`
}

type vhBackup struct {
	File     string    `json:"file"`
	Size     int64     `json:"size"`
	Modified time.Time `json:"modified"`
}

type valheimView struct {
	Files         bool                       `json:"files"`
	FilesHint     string                     `json:"files_hint,omitempty"`
	Writable      bool                       `json:"writable"`
	WritableHint  string                     `json:"writable_hint,omitempty"`
	Lists         map[string][]valheimPerson `json:"lists"`
	Worlds        []vhWorld                  `json:"worlds"`
	Backups       []vhBackup                 `json:"backups"`
	RestartNeeded bool                       `json:"restart_needed"`
}

// getValheim is the server page's Valheim overview.
func (h *handlers) getValheim(w http.ResponseWriter, r *http.Request) {
	srv, ok := h.server(w, r)
	if !ok {
		return
	}
	if srv.Game != GameValheim {
		httpx.WriteError(w, http.StatusNotFound, "not a Valheim server")
		return
	}
	v := valheimView{Lists: map[string][]valheimPerson{}, Worlds: []vhWorld{}, Backups: []vhBackup{}}
	dir, hint := valheimFiles(srv)
	if dir == "" {
		v.FilesHint = hint
		for key := range valheimLists {
			v.Lists[key] = []valheimPerson{}
		}
		httpx.WriteJSON(w, http.StatusOK, v)
		return
	}
	v.Files = true
	v.Writable, v.WritableHint = writable(dir)

	var all []string
	ids := map[string][]string{}
	for key, l := range valheimLists {
		path := filepath.Join(dir, l.file)
		if key == "permitted" {
			path = permittedPath(srv)
		}
		list, _, err := readPermitted(path)
		if err != nil {
			h.log.Warn("valheim list", "server", srv.ID, "list", key, "err", err)
		}
		ids[key] = list.players()
		all = append(all, ids[key]...)
	}
	ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
	names := h.steam.names(ctx, slices.Compact(slices.Sorted(slices.Values(all))))
	cancel()
	for key, list := range ids {
		people := make([]valheimPerson, 0, len(list))
		for _, id := range list {
			people = append(people, valheimPerson{ID: id, Name: names[id]})
		}
		v.Lists[key] = people
	}
	v.Worlds = valheimWorlds(filepath.Join(dir, "worlds_local"))
	v.Backups = valheimBackups(filepath.Join(dir, "backups"))
	v.RestartNeeded = h.restartNeeded(r.Context(), srv)
	httpx.WriteJSON(w, http.StatusOK, v)
}

// valheimWorlds lists the worlds in worlds_local: <name>.fwl (metadata)
// with <name>.db (the world), grouped by name, newest played first.
// Valheim's own .old copies and folders count toward their world.
func valheimWorlds(dir string) []vhWorld {
	out := []vhWorld{}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return out
	}
	byName := map[string]*vhWorld{}
	for _, e := range entries {
		name := e.Name()
		base := strings.TrimSuffix(strings.TrimSuffix(name, ".old"), filepath.Ext(strings.TrimSuffix(name, ".old")))
		if e.IsDir() || strings.HasPrefix(name, ".") {
			continue
		}
		ext := filepath.Ext(strings.TrimSuffix(name, ".old"))
		if ext != ".fwl" && ext != ".db" {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		wd := byName[base]
		if wd == nil {
			wd = &vhWorld{Name: base}
			byName[base] = wd
		}
		wd.Size += info.Size()
		if !strings.HasSuffix(name, ".old") && info.ModTime().After(wd.Modified) {
			wd.Modified = info.ModTime()
		}
	}
	for _, wd := range byName {
		out = append(out, *wd)
	}
	slices.SortFunc(out, func(a, b vhWorld) int { return b.Modified.Compare(a.Modified) })
	return out
}

// valheimBackupFile is a backup the image wrote (worlds-20261129-120000.zip).
var valheimBackupFile = regexp.MustCompile(`^[A-Za-z0-9._-]{1,120}\.(zip|tar\.gz|tgz)$`)

// valheimBackups lists the image's world backups, newest first (max 50).
func valheimBackups(dir string) []vhBackup {
	out := []vhBackup{}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return out
	}
	for _, e := range entries {
		if e.IsDir() || !valheimBackupFile.MatchString(e.Name()) {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		out = append(out, vhBackup{File: e.Name(), Size: info.Size(), Modified: info.ModTime()})
	}
	slices.SortFunc(out, func(a, b vhBackup) int { return b.Modified.Compare(a.Modified) })
	if len(out) > 50 {
		out = out[:50]
	}
	return out
}

// getValheimBackup downloads one of the image's world backups.
func (h *handlers) getValheimBackup(w http.ResponseWriter, r *http.Request) {
	srv, dir, ok := h.filesServer(w, r)
	if !ok {
		return
	}
	name := r.PathValue("file")
	if srv.Game != GameValheim || !valheimBackupFile.MatchString(name) {
		httpx.WriteError(w, http.StatusNotFound, "no such backup")
		return
	}
	path := filepath.Join(dir, "backups", name)
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		httpx.WriteError(w, http.StatusNotFound, "no such backup")
		return
	}
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "couldn't open the backup")
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || info.IsDir() {
		httpx.WriteError(w, http.StatusNotFound, "no such backup")
		return
	}
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", srv.ID+"-"+name))
	http.ServeContent(w, r, name, info.ModTime(), f)
}

// putValheimPlayer adds {player} to {list}; deleteValheimPlayer removes them.
func (h *handlers) putValheimPlayer(w http.ResponseWriter, r *http.Request) {
	h.editValheimList(w, r, true)
}

func (h *handlers) deleteValheimPlayer(w http.ResponseWriter, r *http.Request) {
	h.editValheimList(w, r, false)
}

func (h *handlers) editValheimList(w http.ResponseWriter, r *http.Request, add bool) {
	srv, dir, ok := h.filesServer(w, r)
	if !ok {
		return
	}
	key, id := r.PathValue("list"), r.PathValue("player")
	l, known := valheimLists[key]
	if srv.Game != GameValheim || !known {
		httpx.WriteError(w, http.StatusNotFound, "no such list")
		return
	}
	if !steamID64.MatchString(id) {
		httpx.WriteError(w, http.StatusBadRequest, "not a SteamID64: 17 digits starting with 7656119")
		return
	}
	path := filepath.Join(dir, l.file)
	if key == "permitted" {
		path = permittedPath(srv)
	}
	h.change(w, r, srv, dir, func(_ context.Context, b *backup, _ platform) ([]string, error) {
		h.lists.Lock() // the bot's whitelist route edits the same file
		defer h.lists.Unlock()
		list, _, err := readPermitted(path)
		if err != nil {
			return nil, err
		}
		_, listed := list.ids[id]
		switch {
		case add && listed, !add && !listed:
			return nil, nil // nothing to do; no backup, no restart needed
		case add:
			if len(list.lines) == 0 {
				list.lines = append(list.lines, l.header)
			}
			list.lines = append(list.lines, id)
		default:
			kept := list.lines[:0]
			for _, line := range list.lines {
				if entryID(line) != id {
					kept = append(kept, line)
				}
			}
			list.lines = kept
		}
		if err := b.write(path, list.bytes()); err != nil {
			return nil, err
		}
		who := id
		if name := h.steam.profile(r.Context(), id).Name; name != "" {
			who = name
		}
		if add {
			return []string{"Added " + who + " to " + l.what}, nil
		}
		return []string{"Removed " + who + " from " + l.what}, nil
	})
}

// getSteamResolve turns a pasted profile link, custom URL name or ID into
// {id, name}, for the "add someone" box.
func (h *handlers) getSteamResolve(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), steamTimeout)
	defer cancel()
	id, name, err := h.steam.resolve(ctx, r.URL.Query().Get("q"))
	switch {
	case errors.Is(err, ErrInvalid):
		httpx.WriteError(w, http.StatusBadRequest, strings.TrimPrefix(err.Error(), "invalid: "))
	case errors.Is(err, errNoSteamProfile):
		httpx.WriteError(w, http.StatusNotFound, "Steam doesn't know that profile")
	case err != nil:
		h.log.Warn("steam resolve", "err", err)
		httpx.WriteError(w, http.StatusBadGateway, "couldn't reach Steam; paste the 17-digit SteamID64 instead")
	default:
		httpx.WriteJSON(w, http.StatusOK, valheimPerson{ID: id, Name: name})
	}
}

// getSteamAvatar serves a Steam account's picture (cached a day).
func (h *handlers) getSteamAvatar(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("steamid")
	if !steamID64.MatchString(id) {
		http.NotFound(w, r)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), steamTimeout)
	defer cancel()
	pic, err := h.steam.picture(ctx, id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", http.DetectContentType(pic))
	w.Header().Set("Cache-Control", "private, max-age=86400")
	w.Write(pic)
}
