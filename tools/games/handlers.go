package games

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/XanderOnGithub/home-tools/internal/httpx"
)

const (
	inspectTimeout = 3 * time.Second
	logTail        = 200 // lines of history a log view starts with
)

type handlers struct {
	store  *Store
	docker *Docker // nil: no Docker socket configured (e.g. local dev)
	log    *slog.Logger
	snap   snapshot   // last looked-up views, so the list answers instantly
	acts   activity   // joins and leaves, read from the logs
	heads  *heads     // Minecraft player faces
	busy   busy       // servers with a start/stop/restart running
	lists  sync.Mutex // serializes edits to Valheim's permitted lists
	deploy *Deployer  // creating and removing servers; nil = off
	// Plugins, mods, settings (#70): Modrinth client, changes in progress.
	modrinth *Modrinth
	content  contentState
	steam    *steam // Steam names and pictures for Valheim's lists
	// Valheim mods (mods.go).
	thunderstore *Thunderstore
}

// Register mounts the games API on mux. docker may be nil: servers are
// still listed and editable, but show as unavailable. deploy may be nil:
// creating and removing servers is then off (decision #66).
func Register(mux *http.ServeMux, store *Store, docker *Docker, deploy *Deployer, log *slog.Logger) {
	register(mux, store, docker, deploy, log, NewModrinth())
}

// register is Register with the Modrinth client given (tests use a fake).
func register(mux *http.ServeMux, store *Store, docker *Docker, deploy *Deployer, log *slog.Logger, modrinth *Modrinth) {
	h := &handlers{store: store, docker: docker, log: log, heads: newHeads(), deploy: deploy, modrinth: modrinth, steam: steamClient(), thunderstore: thunderstoreClient()}
	if deploy != nil {
		deploy.store, deploy.docker, deploy.log = store, docker, log
	}
	for _, b := range store.Broken() {
		log.Error("games: server file skipped", "file", b.File, "err", b.Error)
	}
	mux.HandleFunc("GET /api/servers", h.getServers)
	// Valheim (valheim.go): lists, worlds, the image's backups; Steam names.
	mux.HandleFunc("GET /api/servers/{id}/valheim", h.getValheim)
	mux.HandleFunc("PUT /api/servers/{id}/valheim/lists/{list}/{player}", h.putValheimPlayer)
	mux.HandleFunc("DELETE /api/servers/{id}/valheim/lists/{list}/{player}", h.deleteValheimPlayer)
	mux.HandleFunc("GET /api/servers/{id}/valheim/backups/{file}", h.getValheimBackup)
	mux.HandleFunc("GET /api/servers/{id}/valheim/settings", h.getValheimSettings)
	mux.HandleFunc("PUT /api/servers/{id}/valheim/settings", h.putValheimSettings)
	mux.HandleFunc("POST /api/servers/{id}/valheim/settings/{copy}/undo", h.postAppUndo)
	mux.HandleFunc("GET /api/servers/{id}/mods", h.getMods)
	mux.HandleFunc("GET /api/servers/{id}/mods/search", h.getModSearch)
	mux.HandleFunc("POST /api/servers/{id}/mods", h.postMod)
	mux.HandleFunc("DELETE /api/servers/{id}/mods", h.deleteMod)
	mux.HandleFunc("GET /api/thunderstore/icon", h.getThunderstoreIcon)
	mux.HandleFunc("GET /api/steam/resolve", h.getSteamResolve)
	mux.HandleFunc("GET /api/steam/{steamid}/avatar", h.getSteamAvatar)
	// Server files that didn't load (typos made by hand); the page shows them.
	mux.HandleFunc("GET /api/broken-servers", func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteJSON(w, http.StatusOK, store.Broken())
	})
	mux.HandleFunc("PUT /api/servers/{id}", h.putServer)
	mux.HandleFunc("POST /api/servers/{id}/{action}", h.postAction)
	mux.HandleFunc("GET /api/servers/{id}/logs", h.getLogs)
	mux.HandleFunc("GET /api/servers/{id}/heads/{name}", h.getHead)
	mux.HandleFunc("GET /api/servers/{id}/art/{kind}", h.getArt)
	mux.HandleFunc("GET /api/games/{game}/art/{kind}", h.getGameArt)
	// Minecraft over RCON (console.go); more specific than {action} above.
	mux.HandleFunc("POST /api/servers/{id}/console", h.postConsole)
	mux.HandleFunc("GET /api/servers/{id}/whitelist", h.getWhitelist)
	mux.HandleFunc("PUT /api/servers/{id}/whitelist/{player}", h.putWhitelist)
	mux.HandleFunc("DELETE /api/servers/{id}/whitelist/{player}", h.deleteWhitelist)
	// Minecraft control (minecraft.go, #69): lists, world, player actions.
	mux.HandleFunc("GET /api/servers/{id}/minecraft", h.getMinecraft)
	mux.HandleFunc("POST /api/servers/{id}/minecraft", h.postWorld)
	mux.HandleFunc("POST /api/servers/{id}/players/{player}", h.postPlayer)
	mux.HandleFunc("PUT /api/servers/{id}/name", h.putName)
	// Plugins, mods, datapacks, resource pack, server.properties (#70).
	mux.HandleFunc("GET /api/servers/{id}/content", h.getContent)
	mux.HandleFunc("GET /api/servers/{id}/content/search", h.getContentSearch)
	mux.HandleFunc("POST /api/servers/{id}/content", h.postContent)
	mux.HandleFunc("POST /api/servers/{id}/content/update", h.postContentUpdate)
	mux.HandleFunc("DELETE /api/servers/{id}/content", h.deleteContent)
	mux.HandleFunc("GET /api/servers/{id}/properties", h.getProperties)
	mux.HandleFunc("PUT /api/servers/{id}/properties", h.putProperties)
	mux.HandleFunc("GET /api/servers/{id}/backups", h.getBackups)
	mux.HandleFunc("POST /api/servers/{id}/backups/{backup}/restore", h.postRestore)
	mux.HandleFunc("GET /api/modrinth/icon", h.getModrinthIcon)
	// Creating and removing servers through ZimaOS (manage.go, #66).
	mux.HandleFunc("GET /api/catalog", h.getCatalog)
	mux.HandleFunc("POST /api/deploy/check", h.postCheck)
	mux.HandleFunc("POST /api/deploy", h.postDeploy)
	mux.HandleFunc("GET /api/deploy/{job}", h.getDeploy)
	mux.HandleFunc("GET /api/discovered", h.getDiscovered)
	mux.HandleFunc("DELETE /api/servers/{id}", h.deleteServer)
	mux.HandleFunc("GET /api/servers/{id}/audit", h.getAudit)
	mux.HandleFunc("GET /api/servers/{id}/playtime", h.getPlaytime)
}

// serverView is what the browser gets about a server: its config minus
// secrets (no RCON password, no query address), what Docker says about it
// right now, and who's online. Error explains a missing State (Docker
// unreachable, no such container); PlayersError a missing Players.
type serverView struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	Game         Game      `json:"game"`
	Container    string    `json:"container"`
	Archived     bool      `json:"archived,omitempty"`
	State        *State    `json:"state,omitempty"`
	Error        string    `json:"error,omitempty"`
	Players      *Players  `json:"players,omitempty"`
	PlayersError string    `json:"players_error,omitempty"`
	Activity     []Event   `json:"activity,omitempty"`  // joins and leaves, newest first
	Console      bool      `json:"console,omitempty"`   // Minecraft with RCON set up: commands work
	Whitelist    bool      `json:"whitelist,omitempty"` // the whitelist routes work (RCON, or Valheim's permitted list)
	Busy         Action    `json:"busy,omitempty"`      // a start/stop/restart is running right now
	Art          []ArtKind `json:"art,omitempty"`       // pictures in data/games/art (#58): "cover", "icon"
	// Managed: Home Tools created it (#66), so it can remove it.
	Managed bool   `json:"managed,omitempty"`
	Version string `json:"version,omitempty"` // as chosen when created ("LATEST", "1.21.4")
	Address string `json:"address,omitempty"` // what players type to join, "192.168.1.5:25565"
}

func (h *handlers) viewOf(srv Server) serverView {
	console := srv.Game == GameMinecraft && srv.Query != ""
	v := serverView{ID: srv.ID, Name: srv.Name, Game: srv.Game, Container: srv.Container, Archived: srv.Archived,
		Console: console, Whitelist: console || permittedPath(srv) != "", Art: h.store.artOf(srv)}
	if m := srv.Managed; m != nil {
		v.Managed = true
		v.Version = m.Settings["version"]
		if h.deploy != nil && h.deploy.Address != "" && len(m.Ports) > 0 {
			v.Address = h.deploy.Address + ":" + strconv.Itoa(m.Ports[0].Number) // the first port is the game's
		}
	}
	return v
}

// fill asks Docker for srv's state and, if it's running, who's online:
// Minecraft over RCON, Valheim from its log. Joins and leaves come from
// the log for both. Errors are worded for people; details go to the log.
func (h *handlers) fill(ctx context.Context, v *serverView, srv Server) {
	st, err := h.inspect(ctx, srv)
	if err != nil {
		v.Error = err.Error()
		return
	}
	v.State = &st
	if !st.Running {
		v.Activity = h.acts.recentEvents(srv.ID) // the history stays visible
		return
	}
	online, events, logErr := h.acts.update(ctx, h.docker, srv, st)
	if logErr != nil {
		h.log.Warn("activity from log", "server", srv.ID, "err", logErr)
	}
	v.Activity = events

	switch srv.Game {
	case GameMinecraft:
		if srv.Query == "" {
			return
		}
		p, uuids, err := minecraftPlayers(ctx, srv)
		if err != nil {
			h.log.Warn("player query", "server", srv.ID, "err", err)
			v.PlayersError = "couldn't ask the game who's online"
			return
		}
		for name, uuid := range uuids {
			h.heads.remember(name, uuid)
		}
		v.Players = &p
	case GameValheim:
		if logErr != nil {
			v.PlayersError = "couldn't read the server's log"
			return
		}
		p := Players{Online: len(online), Names: online}
		if srv.Query != "" {
			if p.Max, err = valheimMax(ctx, srv); err != nil {
				h.log.Debug("valheim query", "server", srv.ID, "err", err)
			}
		}
		v.Players = &p
	case GameZomboid, GameEnshrouded:
		if srv.Query == "" {
			return
		}
		ask := queryPlayers
		if srv.Game == GameZomboid {
			ask = zomboidPlayers
		}
		p, err := ask(ctx, srv)
		if err != nil {
			h.log.Debug("player query", "server", srv.ID, "err", err)
			v.PlayersError = "couldn't ask the game who's online"
			return
		}
		v.Players = &p
	case GameTerraria, GameSevenDays: // joins and leaves are in the log
		if logErr != nil {
			v.PlayersError = "couldn't read the server's log"
			return
		}
		v.Players = &Players{Online: len(online), Names: online}
	}
}

// getServers lists every server with its live state and players, from
// the snapshot (instant; refreshed in the background when stale).
func (h *handlers) getServers(w http.ResponseWriter, r *http.Request) {
	views := h.snap.get(r.Context(), h.lookAll)
	if views == nil { // the client gave up while the first lookup ran
		return
	}
	httpx.WriteJSON(w, http.StatusOK, views)
}

// lookAll looks up every server in parallel, each step with its own short
// timeout, so one stuck container or game can't hold up the rest. It runs
// in the background (see snapshot), so it doesn't use a request's context.
func (h *handlers) lookAll() []serverView {
	servers := h.store.Servers()
	out := make([]serverView, len(servers))
	var wg sync.WaitGroup
	for i, srv := range servers {
		out[i] = h.viewOf(srv)
		out[i].Busy = h.busy.action(srv.ID)
		if srv.Archived {
			continue
		}
		wg.Go(func() { h.fill(context.Background(), &out[i], srv) })
	}
	wg.Wait()
	return out
}

// inspect returns srv's state, with errors worded for the UI.
func (h *handlers) inspect(ctx context.Context, srv Server) (State, error) {
	if h.docker == nil {
		return State{}, errors.New("Docker isn't connected")
	}
	ctx, cancel := context.WithTimeout(ctx, inspectTimeout)
	defer cancel()
	st, err := h.docker.Inspect(ctx, srv.Container)
	switch {
	case errors.Is(err, ErrNotFound):
		return State{}, fmt.Errorf("no container named %q", srv.Container)
	case err != nil:
		h.log.Error("docker inspect", "server", srv.ID, "err", err)
		return State{}, errors.New("couldn't reach Docker")
	}
	return st, nil
}

// putServer creates or replaces a server's config. Like httpx.PutByID, but
// it answers with the view (no password), not the body it was sent.
func (h *handlers) putServer(w http.ResponseWriter, r *http.Request) {
	var srv Server
	if err := httpx.DecodeJSON(w, r, &srv); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if id := r.PathValue("id"); srv.ID != id {
		httpx.WriteError(w, http.StatusBadRequest, "body id "+srv.ID+" does not match URL id "+id)
		return
	}
	if err := h.store.SaveServer(srv); err != nil {
		if errors.Is(err, ErrInvalid) {
			httpx.WriteError(w, http.StatusBadRequest, err.Error())
			return
		}
		httpx.ServerError(w, r, h.log, err)
		return
	}
	h.snap.reset()
	httpx.WriteJSON(w, http.StatusOK, h.viewOf(srv))
}

// postAction starts, stops or restarts a server's container and answers
// with its new state. Stop and restart can take up to a minute (the game
// saves its world first), so the request waits that long.
func (h *handlers) postAction(w http.ResponseWriter, r *http.Request) {
	srv, ok := h.server(w, r)
	if !ok {
		return
	}
	a := Action(r.PathValue("action"))
	if !slices.Contains([]Action{ActionStart, ActionStop, ActionRestart}, a) {
		httpx.WriteError(w, http.StatusNotFound, "unknown action "+string(a))
		return
	}
	if h.docker == nil {
		httpx.WriteError(w, http.StatusServiceUnavailable, "Docker isn't connected")
		return
	}
	// One action per server at a time: a second restart (another tab, the
	// Discord bot) would only queue up behind the first in Docker.
	if running, ok := h.busy.begin(srv.ID, a); !ok {
		httpx.WriteError(w, http.StatusConflict, srv.Name+" is already "+running.ing()+"; try again in a minute")
		return
	}
	defer h.busy.end(srv.ID)
	h.snap.setBusy(srv.ID, a) // the list says "Restarting…" for everyone meanwhile
	defer h.snap.setBusy(srv.ID, "")
	ctx, cancel := context.WithTimeout(r.Context(), (stopTimeoutSec+30)*time.Second)
	defer cancel()
	err := h.docker.Do(ctx, srv.Container, a)
	h.audit().Record(string(a), srv.ID, err == nil, "")
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			httpx.WriteError(w, http.StatusBadGateway, fmt.Sprintf("no container named %q", srv.Container))
			return
		}
		h.log.Error("docker action", "server", srv.ID, "action", a, "err", err)
		httpx.WriteError(w, http.StatusBadGateway, "Docker couldn't "+string(a)+" it; see the server log")
		return
	}
	h.log.Info("server action", "server", srv.ID, "action", a)
	v := h.viewOf(srv)
	h.fill(r.Context(), &v, srv)
	h.snap.put(v) // the list shows the new state at once
	httpx.WriteJSON(w, http.StatusOK, v)
}

// getLogs streams a server's log as Server-Sent Events (decision #37): the
// last logTail lines, then new ones live. Each line is one "data:" event;
// "event: end" means the container stopped (the stream is over), and
// "event: failure" carries a message (not "error": EventSource uses that
// name for its own connection errors). The browser's EventSource reconnects
// by itself after a network blip; the UI clears its lines on (re)open,
// since the stream always starts with the tail again.
func (h *handlers) getLogs(w http.ResponseWriter, r *http.Request) {
	srv, ok := h.server(w, r)
	if !ok {
		return
	}
	if h.docker == nil {
		httpx.WriteError(w, http.StatusServiceUnavailable, "Docker isn't connected")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)
	rc := http.NewResponseController(w)

	send := func(event, data string) error {
		var b strings.Builder
		if event != "" {
			b.WriteString("event: " + event + "\n")
		}
		// A data field can't contain a newline; lines never do here.
		b.WriteString("data: " + data + "\n\n")
		if _, err := w.Write([]byte(b.String())); err != nil {
			return err // the browser went away
		}
		return rc.Flush()
	}

	err := h.docker.Logs(r.Context(), srv.Container, logTail, func(line string) error {
		return send("", line)
	})
	switch {
	case r.Context().Err() != nil:
		// The viewer closed the page; nothing to say.
	case errors.Is(err, ErrNotFound):
		_ = send("failure", fmt.Sprintf("no container named %q", srv.Container))
	case err != nil:
		h.log.Error("docker logs", "server", srv.ID, "err", err)
		_ = send("failure", "lost the connection to Docker")
	default:
		_ = send("end", "")
	}
}

// getHead answers a Minecraft player's face as an 8×8 PNG (decision #40),
// or 404 when there's none (unknown player, offline-mode server, Mojang
// unreachable). Only players this server has listed have one.
func (h *handlers) getHead(w http.ResponseWriter, r *http.Request) {
	srv, ok := h.server(w, r)
	if !ok {
		return
	}
	if srv.Game != GameMinecraft {
		httpx.WriteError(w, http.StatusNotFound, "only Minecraft players have heads")
		return
	}
	face, err := h.heads.face(r.Context(), r.PathValue("name"))
	if err != nil {
		if !errors.Is(err, errNoHead) {
			h.log.Warn("player head", "server", srv.ID, "err", err)
		}
		httpx.WriteError(w, http.StatusNotFound, "no head for "+r.PathValue("name"))
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "public, max-age=86400") // a day, like the server's own cache
	w.Write(face)
}

// getArt answers a server's cover or icon from data/games/art (#58), or
// 404 when there's none. ServeContent handles If-Modified-Since, so a
// browser revalidates cheaply and a replaced file shows on the next look.
func (h *handlers) getArt(w http.ResponseWriter, r *http.Request) {
	srv, ok := h.server(w, r)
	if !ok {
		return
	}
	kind := ArtKind(r.PathValue("kind"))
	if !slices.Contains(allArtKinds, kind) {
		httpx.WriteError(w, http.StatusNotFound, "no such picture: "+string(kind))
		return
	}
	path, mime := h.store.ArtPath(srv, kind)
	h.serveArt(w, r, path, mime, string(kind)+" for "+srv.ID)
}

// getGameArt serves a game's own picture: the catalog's cover and icon,
// and the ZimaOS app icon (#73).
func (h *handlers) getGameArt(w http.ResponseWriter, r *http.Request) {
	game, kind := Game(r.PathValue("game")), ArtKind(r.PathValue("kind"))
	if !slices.Contains(AllGames, game) || !slices.Contains(gameArtKinds, kind) {
		httpx.WriteError(w, http.StatusNotFound, "no such picture")
		return
	}
	path, mime := h.store.GameArtPath(game, kind)
	h.serveArt(w, r, path, mime, string(kind)+" for "+string(game))
}

func (h *handlers) serveArt(w http.ResponseWriter, r *http.Request, path, mime, what string) {
	if path == "" {
		httpx.WriteError(w, http.StatusNotFound, "no "+what)
		return
	}
	f, err := os.Open(path)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "no "+what)
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		httpx.ServerError(w, r, h.log, fmt.Errorf("art %s: %w", path, err))
		return
	}
	w.Header().Set("Content-Type", mime)
	w.Header().Set("Cache-Control", "no-cache") // always revalidate: a 304 is cheap, a stale cover isn't
	http.ServeContent(w, r, "", info.ModTime(), f)
}

// busy records which servers have an action running. The zero value is
// ready to use. Lookups are O(1) map operations under one mutex: there are
// a handful of servers and actions take seconds, so contention is nil.
type busy struct {
	mu sync.Mutex
	by map[string]Action // server ID → the action running
}

// begin marks id busy with a. If id is already busy it returns the action
// that's running and false; the caller must not go ahead.
func (b *busy) begin(id string, a Action) (Action, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if running, ok := b.by[id]; ok {
		return running, false
	}
	if b.by == nil {
		b.by = make(map[string]Action)
	}
	b.by[id] = a
	return a, true
}

// end marks id idle again.
func (b *busy) end(id string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.by, id)
}

// action returns what's running on id, or "" when nothing is.
func (b *busy) action(id string) Action {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.by[id]
}

// server looks up {id}, answering 404 itself when it's unknown.
func (h *handlers) server(w http.ResponseWriter, r *http.Request) (Server, bool) {
	srv, ok := h.store.Server(r.PathValue("id"))
	if !ok {
		httpx.WriteError(w, http.StatusNotFound, "no server "+r.PathValue("id"))
	}
	return srv, ok
}
