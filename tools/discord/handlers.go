package discord

import (
	"errors"
	"fmt"
	"hash/fnv"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/XanderOnGithub/home-tools/internal/httpx"
	"github.com/bwmarrin/discordgo"
)

// The settings page's API (decision #42). LAN-only like every tool (#2);
// no login (#10). The bot token never appears here: it's an environment
// variable, not a setting.

type handlers struct {
	store *Store
	bot   *Bot
	log   *slog.Logger
}

// Register mounts the Discord tool's API on mux.
func Register(mux *http.ServeMux, store *Store, bot *Bot, log *slog.Logger) {
	h := &handlers{store: store, bot: bot, log: log}
	mux.HandleFunc("GET /api/config", h.getConfig)
	mux.HandleFunc("PUT /api/config", h.putConfig)
	mux.HandleFunc("GET /api/bot", h.getBot)
	mux.HandleFunc("DELETE /api/requests/{user}", h.deleteRequest)
	mux.HandleFunc("POST /api/poll", h.postPoll)
	mux.HandleFunc("POST /api/poll/reset", h.resetPack)
	mux.HandleFunc("POST /api/send", h.postSend)
	mux.HandleFunc("GET /api/members", h.getMembers)
	mux.HandleFunc("GET /api/members/{user}/avatar", h.getAvatar)
	mux.HandleFunc("GET /api/blob", h.getBlob)
	mux.HandleFunc("GET /api/persona.gif", h.getPersonaImage)
	mux.HandleFunc("GET /api/persona.png", h.getPersonaImage) // still: for reduced motion
}

func (h *handlers) getConfig(w http.ResponseWriter, r *http.Request) {
	httpx.WriteJSON(w, http.StatusOK, h.store.Config())
}

// putConfig replaces the whole config. The body's revision must be the
// current one (409 otherwise), so a stale tab can't undo newer changes.
func (h *handlers) putConfig(w http.ResponseWriter, r *http.Request) {
	var cfg Config
	if err := httpx.DecodeJSON(w, r, &cfg); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	// A page from before packs (#47) sends the old question list and no
	// packs; saving that would bring the default packs back.
	if cfg.Features.Poll.Questions != nil {
		httpx.WriteError(w, http.StatusBadRequest, "The poll packs are missing. Reload the page and try again.")
		return
	}
	// JSON null for a list decodes to nil; store them as empty lists.
	if cfg.Names == nil {
		cfg.Names = []string{}
	}
	if cfg.StatusBoards == nil {
		cfg.StatusBoards = []StatusBoard{}
	}
	if cfg.Verified == nil {
		cfg.Verified = []VerifiedUser{}
	}
	saved, err := h.store.SaveConfig(cfg)
	switch {
	case errors.Is(err, ErrInvalid):
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	case errors.Is(err, ErrConflict):
		httpx.WriteError(w, http.StatusConflict, err.Error())
		return
	case err != nil:
		httpx.ServerError(w, r, h.log, err)
		return
	}
	h.log.Info("discord settings saved", "revision", saved.Revision)
	h.bot.Changed()
	httpx.WriteJSON(w, http.StatusOK, saved)
}

// botView is everything the settings page shows besides the config.
type botView struct {
	BotView
	Requests     []AccessRequest   `json:"requests"`
	Usage        []CommandUse      `json:"usage"`               // who ran which command, newest first
	NextPoll     *time.Time        `json:"next_poll,omitempty"` // nil: the poll is off
	PollAsked    map[string]string `json:"poll_asked"`          // this round: question key → date asked
	Status       string            `json:"status,omitempty"`    // the bot's custom status right now
	Servers      []serverOption    `json:"servers"`             // for picking a status board's server
	ServersError string            `json:"servers_error,omitempty"`
}

type serverOption struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Game      string `json:"game"`
	Whitelist bool   `json:"whitelist"`
}

func (h *handlers) getBot(w http.ResponseWriter, r *http.Request) {
	v := botView{BotView: h.bot.View(), Requests: h.store.Requests(), Usage: h.store.Usage(), Servers: []serverOption{}}
	if v.Usage == nil {
		v.Usage = []CommandUse{}
	}
	v.Status = h.bot.Status()
	if v.PollAsked, _ = h.store.AskedPolls(); v.PollAsked == nil {
		v.PollAsked = map[string]string{}
	}
	if next := h.bot.NextPoll(); !next.IsZero() {
		v.NextPoll = &next
	}
	list, err := h.bot.gameServers(r.Context(), 10*time.Second)
	if err != nil {
		h.log.Warn("discord games list", "err", err)
		v.ServersError = "Couldn't reach the games tool, so its servers can't be listed right now."
	}
	for _, s := range list {
		v.Servers = append(v.Servers, serverOption{ID: s.ID, Name: s.Name, Game: s.Game, Whitelist: s.Whitelist})
	}
	slices.SortFunc(v.Servers, func(a, b serverOption) int { return compareFold(a.Name, b.Name) })
	httpx.WriteJSON(w, http.StatusOK, v)
}

// postPoll posts the next poll now (for trying it out, or a slow day).
func (h *handlers) postPoll(w http.ResponseWriter, r *http.Request) {
	if err := h.bot.PostPollNow(); err != nil {
		h.log.Warn("discord poll now", "err", err)
		httpx.WriteError(w, http.StatusConflict, "Couldn't post the poll: "+pollProblem(err))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// resetPack forgets which of a pack's questions were asked this round,
// so all of them can come up again: {"pack": "Overwatch"}.
func (h *handlers) resetPack(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Pack string `json:"pack"`
	}
	if err := httpx.DecodeJSON(w, r, &body); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	packs := h.store.Config().Features.Poll.Packs
	i := slices.IndexFunc(packs, func(p PollPack) bool { return p.Name == body.Pack })
	if i < 0 {
		httpx.WriteError(w, http.StatusNotFound, "There's no poll pack called "+strconv.Quote(body.Pack)+".")
		return
	}
	var keys []string
	for _, q := range packs[i].Questions {
		keys = append(keys, q.key())
	}
	if err := h.store.ForgetAsked(keys); err != nil {
		httpx.ServerError(w, r, h.log, err)
		return
	}
	h.log.Info("discord poll pack reset", "pack", body.Pack)
	w.WriteHeader(http.StatusNoContent)
}

// postSend posts a message and/or poll from the Send page (#59) and
// answers with a link to it: 201 {"url"}. 400 = a rule broke, 409 = the
// bot can't post it (offline, unknown channel, Discord refused).
func (h *handlers) postSend(w http.ResponseWriter, r *http.Request) {
	var p Post
	if err := httpx.DecodeJSON(w, r, &p); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	url, err := h.bot.Send(p)
	switch {
	case errors.Is(err, ErrInvalid):
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
	case err != nil:
		h.log.Warn("discord send", "channel", p.ChannelID, "err", err)
		httpx.WriteError(w, http.StatusConflict, "Couldn't post it: "+sendProblem(err))
	default:
		httpx.WriteJSON(w, http.StatusCreated, map[string]string{"url": url})
	}
}

// getMembers searches the bot's servers for people by name (#61):
// ?q=jo → [{user_id, name, username}]. 400 = no or too long a query;
// 409 = the bot is offline or Discord refused.
func (h *handlers) getMembers(w http.ResponseWriter, r *http.Request) {
	list, err := h.bot.SearchMembers(r.URL.Query().Get("q"))
	switch {
	case errors.Is(err, ErrInvalid):
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
	case err != nil:
		h.log.Warn("discord member search", "err", err)
		msg := err.Error()
		if rest := (*discordgo.RESTError)(nil); errors.As(err, &rest) {
			msg = "Discord refused the search; try again in a moment."
		}
		httpx.WriteError(w, http.StatusConflict, "Couldn't search: "+msg)
	default:
		if list == nil {
			list = []Member{}
		}
		httpx.WriteJSON(w, http.StatusOK, list)
	}
}

// getAvatar answers a person's Discord avatar (64 px), fetched and cached
// here so the browser never calls Discord (#61). 404 when there's none to
// be had (unknown user, bot offline, Discord down); the page shows a
// placeholder then.
func (h *handlers) getAvatar(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("user")
	if !snowflake.MatchString(id) {
		httpx.WriteError(w, http.StatusBadRequest, "not a Discord user ID")
		return
	}
	img, mime, err := h.bot.faces.avatar(r.Context(), id)
	if err != nil {
		if !errors.Is(err, errOffline) {
			h.log.Debug("discord avatar", "user", id, "err", err)
		}
		httpx.WriteError(w, http.StatusNotFound, "no avatar for "+id)
		return
	}
	w.Header().Set("Content-Type", mime)
	w.Header().Set("Cache-Control", "private, max-age=3600") // an hour: people change pictures
	w.Write(img)
}

// sendProblem words a send error for people, like pollProblem.
func sendProblem(err error) string {
	var rest *discordgo.RESTError
	if errors.As(err, &rest) {
		return "Discord refused it. Check that the bot may send messages (and polls) in that channel."
	}
	return err.Error()
}

// pollProblem words a poll error for people: ours as they are, Discord's
// as the likely cause.
func pollProblem(err error) string {
	var rest *discordgo.RESTError
	if errors.As(err, &rest) {
		return "Discord refused it. Check that the bot may post polls in that channel."
	}
	return err.Error()
}

// getBlob draws a blob exactly as /blob does, for the settings page's
// preview and download: ?name=Jim&color=blue[&animated=1]. Same input,
// same image, so browsers may cache it for good.
func (h *handlers) getBlob(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	name, c := strings.TrimSpace(q.Get("name")), Color(q.Get("color"))
	hex, ok := colorHex[c]
	if len(c) == 7 && c[0] == '#' {
		value, err := strconv.ParseUint(string(c[1:]), 16, 24)
		hex, ok = uint32(value), err == nil
	}
	if !ok || name == "" || utf8.RuneCountInString(name) > maxNameLen {
		httpx.WriteError(w, http.StatusBadRequest, fmt.Sprintf("needs a color and a name of 1–%d characters", maxNameLen))
		return
	}
	var data []byte
	var err error
	if q.Get("animated") == "1" {
		w.Header().Set("Content-Type", "image/gif")
		data, err = blobGIF(name, hex, blobGIFPx)
	} else {
		w.Header().Set("Content-Type", "image/png")
		data, err = blobPNG(name, hex, blobPNGPx)
	}
	if err != nil {
		httpx.ServerError(w, r, h.log, err)
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	w.Write(data)
}

func (h *handlers) deleteRequest(w http.ResponseWriter, r *http.Request) {
	if err := h.store.DismissRequest(r.PathValue("user")); err != nil {
		httpx.ServerError(w, r, h.log, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// getPersonaImage serves today's avatar, exactly what Discord gets: the
// animated GIF, or the still PNG at /api/persona.png. The ETag is the
// persona, so browsers revalidate cheaply and pick up a new day (or a
// renamed list) at once.
func (h *handlers) getPersonaImage(w http.ResponseWriter, r *http.Request) {
	p := h.bot.Persona()
	still := strings.HasSuffix(r.URL.Path, ".png")
	h32 := fnv.New32a()
	h32.Write([]byte(p.Name)) // names may be non-ASCII; headers shouldn't be
	etag := fmt.Sprintf(`"%s-%s-%x-%t"`, p.Date, p.Color, h32.Sum32(), still)
	w.Header().Set("ETag", etag)
	w.Header().Set("Cache-Control", "no-cache") // always revalidate (cheap: 304)
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	gifData, pngData, err := h.bot.avatars.get(p)
	if err != nil {
		httpx.ServerError(w, r, h.log, err)
		return
	}
	if still {
		w.Header().Set("Content-Type", "image/png")
		w.Write(pngData)
		return
	}
	w.Header().Set("Content-Type", "image/gif")
	w.Write(gifData)
}
