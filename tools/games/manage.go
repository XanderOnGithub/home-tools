package games

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/XanderOnGithub/home-tools/internal/httpx"
)

// Routes for creating and removing servers (decision #66). Like the rest of
// the API there's no login (#10); what keeps this safe is that browsers
// only ever choose a game and its settings (see Deployer), the
// cross-site check in httpx.Secure, and the confirmation removing needs.

// catalogGame is one game in the wizard's catalog, with its settings.
type catalogGame struct {
	GameInfo
	Fields []Field   `json:"fields"`
	Art    []ArtKind `json:"art,omitempty"` // the game's own pictures (#73)
}

type catalog struct {
	Games []catalogGame `json:"games"`
	// Ready says whether creating works; Reason says why not.
	Ready   bool   `json:"ready"`
	Reason  string `json:"reason,omitempty"`
	Storage string `json:"storage,omitempty"` // where new servers' files go
}

func (h *handlers) getCatalog(w http.ResponseWriter, r *http.Request) {
	c := catalog{Reason: h.deploy.Reason()}
	c.Ready = c.Reason == ""
	if h.deploy != nil {
		c.Storage = h.deploy.storage
	}
	for _, a := range adapters {
		c.Games = append(c.Games, catalogGame{GameInfo: a.Info(), Fields: allFields(a), Art: h.store.gameArtOf(a.Info().ID)})
	}
	httpx.WriteJSON(w, http.StatusOK, c)
}

// deployReady answers 503 itself when creating is off.
func (h *handlers) deployReady(w http.ResponseWriter) bool {
	if reason := h.deploy.Reason(); reason != "" {
		httpx.WriteError(w, http.StatusServiceUnavailable, reason)
		return false
	}
	return true
}

// writeDeployErr answers a failed check: 400 for settings (and things
// ZimaOS refused), 502 when ZimaOS itself failed.
func writeDeployErr(w http.ResponseWriter, err error) {
	status := http.StatusBadGateway
	if errors.Is(err, ErrInvalid) {
		status = http.StatusBadRequest
	}
	httpx.WriteError(w, status, strings.TrimPrefix(err.Error(), ErrInvalid.Error()+": "))
}

// postCheck validates a wizard's settings (ZimaOS dry run included) and
// answers with the review.
func (h *handlers) postCheck(w http.ResponseWriter, r *http.Request) {
	var req Request
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if !h.deployReady(w) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), time.Minute)
	defer cancel()
	review, err := h.deploy.check(ctx, req)
	if err != nil {
		writeDeployErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, review)
}

// postDeploy starts creating a server and answers 202 with the job to poll.
func (h *handlers) postDeploy(w http.ResponseWriter, r *http.Request) {
	var req Request
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if !h.deployReady(w) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), time.Minute)
	defer cancel()
	job, err := h.deploy.start(ctx, req)
	if err != nil {
		writeDeployErr(w, err)
		return
	}
	h.log.Info("deploy started", "server", job.ServerID, "game", req.Game)
	h.snap.reset() // the new server shows up in the list
	httpx.WriteJSON(w, http.StatusAccepted, job)
}

func (h *handlers) getDeploy(w http.ResponseWriter, r *http.Request) {
	var job *Job
	if h.deploy != nil {
		job = h.deploy.Job(r.PathValue("job"))
	}
	if job == nil {
		httpx.WriteError(w, http.StatusNotFound, "no such deployment (Home Tools may have restarted; the server's page shows how it's doing)")
		return
	}
	if job.Done {
		h.snap.reset()
	}
	httpx.WriteJSON(w, http.StatusOK, job)
}

// discovered is a game server ZimaOS runs that Home Tools doesn't know yet.
type discovered struct {
	App       string `json:"app"`
	Title     string `json:"title"`
	Game      Game   `json:"game"`
	Container string `json:"container,omitempty"`
	Image     string `json:"image"`
	Status    string `json:"status"`
}

// getDiscovered lists ZimaOS apps whose image is a game Home Tools knows
// but whose container isn't one of its servers. Nothing is changed or
// added (spec §11: never touch an existing server on discovery).
func (h *handlers) getDiscovered(w http.ResponseWriter, r *http.Request) {
	if h.deploy == nil || h.deploy.zima == nil {
		httpx.WriteJSON(w, http.StatusOK, []discovered{})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	apps, err := h.deploy.zima.Apps(ctx)
	if err != nil {
		writeDeployErr(w, h.deploy.zimaErr("couldn't list ZimaOS's apps", err))
		return
	}
	known := map[string]bool{}
	for _, s := range h.store.Servers() {
		if s.Archived {
			continue
		}
		known[strings.ToLower(s.Container)] = true
		if s.Managed != nil {
			known[strings.ToLower(s.Managed.App)] = true
		}
	}
	out := []discovered{}
	for _, app := range apps {
		if known[strings.ToLower(app.ID)] {
			continue
		}
		for _, s := range app.Services {
			g := gameOfImage(s.Image)
			if g == "" || known[strings.ToLower(s.Container)] {
				continue
			}
			out = append(out, discovered{App: app.ID, Title: app.Title, Game: g, Container: s.Container, Image: s.Image, Status: app.Status})
			break
		}
	}
	slices.SortFunc(out, func(a, b discovered) int { return strings.Compare(a.Title, b.Title) })
	httpx.WriteJSON(w, http.StatusOK, out)
}

// gameOfImage says which game an image runs ("itzg/minecraft-server:java21"
// → minecraft), or "" for none Home Tools knows.
func gameOfImage(image string) Game {
	name, _, _ := strings.Cut(strings.ToLower(image), "@")
	if i := strings.LastIndex(name, ":"); i > strings.LastIndex(name, "/") {
		name = name[:i]
	}
	name = strings.TrimPrefix(name, "docker.io/")
	for _, a := range adapters {
		if slices.Contains(a.Info().Images, name) {
			return a.Info().ID
		}
	}
	return ""
}

// deleteServer removes a server Home Tools created: its ZimaOS app goes,
// its file is archived. The body must repeat the server's name, so a
// stray request can't remove one; delete_files also deletes its world.
func (h *handlers) deleteServer(w http.ResponseWriter, r *http.Request) {
	srv, ok := h.server(w, r)
	if !ok {
		return
	}
	var body struct {
		Confirm     string `json:"confirm"`
		DeleteFiles bool   `json:"delete_files"`
	}
	if err := httpx.DecodeJSON(w, r, &body); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if body.Confirm != srv.Name {
		httpx.WriteError(w, http.StatusBadRequest, "type the server's name exactly to remove it")
		return
	}
	if !h.deployReady(w) {
		return
	}
	if _, ok := h.busy.begin(srv.ID, "remove"); !ok {
		httpx.WriteError(w, http.StatusConflict, srv.Name+" is busy; try again in a minute")
		return
	}
	defer h.busy.end(srv.ID)
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()
	if err := h.deploy.remove(ctx, srv, body.DeleteFiles); err != nil {
		writeDeployErr(w, err)
		return
	}
	h.log.Info("server removed", "server", srv.ID, "delete_files", body.DeleteFiles)
	h.snap.reset()
	w.WriteHeader(http.StatusNoContent)
}

// getAudit answers the server's management history, newest first.
func (h *handlers) getAudit(w http.ResponseWriter, r *http.Request) {
	srv, ok := h.server(w, r)
	if !ok {
		return
	}
	entries, err := h.audit().Recent(srv.ID, 50)
	if err != nil {
		httpx.ServerError(w, r, h.log, err)
		return
	}
	if entries == nil {
		entries = []Entry{}
	}
	httpx.WriteJSON(w, http.StatusOK, entries)
}

// audit is the audit log, or nil (records nothing) without a deployer.
func (h *handlers) audit() *Audit {
	if h.deploy == nil {
		return nil
	}
	return h.deploy.audit
}
