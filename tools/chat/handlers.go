package chat

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/XanderOnGithub/home-tools/internal/httpx"
	"github.com/XanderOnGithub/home-tools/internal/users"
)

const (
	maxHistory    = 12   // messages sent to the model: a small context
	maxMessageLen = 4000 // characters per message
)

type handlers struct {
	chat  *Chat
	users *users.Store
	log   *slog.Logger
}

// Register mounts the chat API on mux.
func Register(mux *http.ServeMux, c *Chat, us *users.Store, log *slog.Logger) {
	h := &handlers{chat: c, users: us, log: log}
	mux.HandleFunc("GET /api/status", h.getStatus)
	mux.HandleFunc("POST /api/chat", h.postChat)
	mux.HandleFunc("POST /api/actions/{id}/confirm", h.postConfirm)
	mux.HandleFunc("POST /api/actions/{id}/cancel", h.postCancel)
}

// getStatus says which model answers and whether it can right now.
func (h *handlers) getStatus(w http.ResponseWriter, r *http.Request) {
	v := struct {
		Model string `json:"model"`
		Ready bool   `json:"ready"`
		Error string `json:"error,omitempty"`
	}{Model: h.chat.model.Name(), Ready: true}
	if err := h.chat.model.Check(r.Context()); err != nil {
		v.Ready, v.Error = false, err.Error()
	}
	httpx.WriteJSON(w, http.StatusOK, v)
}

// chatRequest is one message with the conversation so far (the page keeps
// it; nothing is stored here).
type chatRequest struct {
	User     string   `json:"user"`
	Tags     []string `json:"tags,omitempty"` // @games etc.: only those areas' tools
	Messages []struct {
		Role    string `json:"role"` // user or assistant
		Content string `json:"content"`
	} `json:"messages"`
}

// postChat answers as Server-Sent Events: token (text), tool (what it's
// looking up), action (a card to confirm), error, then done.
func (h *handlers) postChat(w http.ResponseWriter, r *http.Request) {
	var req chatRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	u, ok := h.users.User(req.User)
	if !ok {
		httpx.WriteError(w, http.StatusNotFound, "profile "+req.User+" not found")
		return
	}
	n := len(req.Messages)
	if n == 0 || req.Messages[n-1].Role != "user" {
		httpx.WriteError(w, http.StatusBadRequest, "the last message must be yours")
		return
	}
	for _, t := range req.Tags {
		if !slices.Contains(Areas, t) {
			httpx.WriteError(w, http.StatusBadRequest, "unknown tag @"+t)
			return
		}
	}
	history := make([]Message, 0, maxHistory)
	for _, m := range req.Messages[max(0, n-maxHistory):] {
		if m.Role != "user" && m.Role != "assistant" {
			httpx.WriteError(w, http.StatusBadRequest, "role must be user or assistant")
			return
		}
		if utf8.RuneCountInString(m.Content) > maxMessageLen {
			httpx.WriteError(w, http.StatusBadRequest, fmt.Sprintf("messages can be at most %d characters", maxMessageLen))
			return
		}
		history = append(history, Message{Role: m.Role, Content: m.Content})
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no")
	rc := http.NewResponseController(w)
	send := func(e Event) {
		b, _ := json.Marshal(e.Data)
		fmt.Fprintf(w, "event: %s\ndata: %s\n\n", e.Type, b)
		rc.Flush()
	}
	// A slow first answer (the model loading onto the GPU) still ends.
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Minute)
	defer cancel()
	if err := h.chat.Reply(ctx, u, history, req.Tags, send); err != nil {
		if r.Context().Err() == nil {
			h.log.Warn("chat reply", "err", err)
			msg := err.Error()
			if errors.Is(err, context.DeadlineExceeded) {
				msg = "The model took too long to answer."
			}
			send(Event{"error", map[string]string{"message": msg}})
		}
	}
	send(Event{"done", struct{}{}})
}

// postConfirm runs a card: the one place a change happens.
func (h *handlers) postConfirm(w http.ResponseWriter, r *http.Request) {
	// Not cut short if the page closes: a half-done restart helps nobody.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 3*time.Minute)
	defer cancel()
	v, err := h.chat.actions.Confirm(ctx, r.PathValue("id"), h.chat.now())
	if err != nil {
		h.actionError(w, err)
		return
	}
	h.log.Info("chat action", "title", v.Title, "state", v.State, "result", v.Result)
	httpx.WriteJSON(w, http.StatusOK, v)
}

func (h *handlers) postCancel(w http.ResponseWriter, r *http.Request) {
	v, err := h.chat.actions.Cancel(r.PathValue("id"), h.chat.now())
	if err != nil {
		h.actionError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, v)
}

func (h *handlers) actionError(w http.ResponseWriter, err error) {
	status := http.StatusConflict
	if errors.Is(err, ErrNoAction) {
		status = http.StatusGone
	}
	httpx.WriteError(w, status, capitalize(err.Error()))
}

// capitalize starts a sentence for people: "this was…" → "This was…".
func capitalize(s string) string {
	if s == "" {
		return s
	}
	r, n := utf8.DecodeRuneInString(s)
	return string(unicode.ToUpper(r)) + s[n:]
}
