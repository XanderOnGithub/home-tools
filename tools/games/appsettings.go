package games

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/XanderOnGithub/home-tools/internal/httpx"
	"github.com/XanderOnGithub/home-tools/internal/jsonfile"
)

// Valheim's app settings (phase 3, Xander: "Yes, with a copy kept"): mods
// on (BEPINEX), which world (WORLD_NAME) and the world modifiers (flags in
// SERVER_ARGS) aren't files but settings of the server's ZimaOS app. Home
// Tools changes them through ZimaOS's app API, the way its settings page
// does. Applying recreates the container, which is a restart, so it only
// ever happens when someone presses "Save and restart" (the UI confirms).
// Before every change the app's settings as they were are kept in
// backups/<server>/app/<time>.json; Undo applies one of those again.

// Valheim's world modifiers, as the dedicated server takes them on its
// command line: -preset <name>, -modifier <key> <value>, -setkey <key>.
var (
	valheimPresets   = []string{"normal", "casual", "easy", "hard", "hardcore", "immersive", "hammer"}
	valheimModifiers = map[string][]string{
		"combat":       {"veryeasy", "easy", "hard", "veryhard"},
		"deathpenalty": {"casual", "veryeasy", "easy", "hard", "hardcore"},
		"resources":    {"muchless", "less", "more", "muchmore", "most"},
		"raids":        {"none", "muchless", "less", "more", "muchmore"},
		"portals":      {"casual", "hard", "veryhard"},
	}
	valheimKeys = []string{"nobuildcost", "playerevents", "passivemobs", "nomap"}
)

// vhSettings is what the page edits. Empty preset or modifier = default.
type vhSettings struct {
	Mods      bool              `json:"mods"`
	World     string            `json:"world"`
	Preset    string            `json:"preset"`
	Modifiers map[string]string `json:"modifiers"`
	Keys      []string          `json:"keys"`
}

type vhSettingsView struct {
	Available bool        `json:"available"`
	Hint      string      `json:"hint,omitempty"`
	App       string      `json:"app,omitempty"`
	Settings  *vhSettings `json:"settings,omitempty"`
	History   []appCopy   `json:"history"`
}

// appCopy is a kept copy of an app's settings, from before a change.
type appCopy struct {
	ID    string    `json:"id"`
	At    time.Time `json:"at"`
	Label string    `json:"label"`
	App   string    `json:"app"`
	// Compose is the whole project as ZimaOS sent it.
	Compose json.RawMessage `json:"compose,omitempty"`
}

// findApp finds the ZimaOS app running srv's container.
func (h *handlers) findApp(ctx context.Context, srv Server) (ZimaApp, string, error) {
	if h.deploy == nil || h.deploy.zima == nil {
		return ZimaApp{}, "", errors.New("Home Tools isn't signed in to ZimaOS (ZIMAOS_USERNAME), so it can't change the app's settings")
	}
	apps, err := h.deploy.zima.Apps(ctx)
	if err != nil {
		return ZimaApp{}, "", fmt.Errorf("couldn't list ZimaOS's apps: %w", err)
	}
	for _, a := range apps {
		if srv.Managed != nil && a.ID == srv.Managed.App {
			return a, h.serviceOf(a, srv), nil
		}
		for _, s := range a.Services {
			if s.Container == srv.Container || (s.Container == "" && (s.Name == srv.Container || a.ID+"-"+s.Name+"-1" == srv.Container)) {
				return a, s.Name, nil
			}
		}
	}
	return ZimaApp{}, "", fmt.Errorf("no ZimaOS app runs the container %q", srv.Container)
}

func (h *handlers) serviceOf(a ZimaApp, srv Server) string {
	for _, s := range a.Services {
		if s.Container == srv.Container {
			return s.Name
		}
	}
	if len(a.Services) > 0 {
		return a.Services[0].Name
	}
	return ""
}

// composeEnv reads one service's environment, as a map or a list.
func composeEnv(compose json.RawMessage, service string) (map[string]string, error) {
	svc, err := composeService(compose, service)
	if err != nil {
		return nil, err
	}
	env := map[string]string{}
	switch e := svc["environment"].(type) {
	case map[string]any:
		for k, v := range e {
			if v != nil {
				env[k] = fmt.Sprint(v)
			}
		}
	case []any:
		for _, item := range e {
			if s, ok := item.(string); ok {
				k, v, _ := strings.Cut(s, "=")
				env[k] = v
			}
		}
	}
	return env, nil
}

// composeService finds a service in a compose project (a map by name, or
// a list with "name" fields, as composeServices handles).
func composeService(compose json.RawMessage, service string) (map[string]any, error) {
	var project map[string]any
	if err := json.Unmarshal(compose, &project); err != nil {
		return nil, err
	}
	return findService(project, service)
}

func findService(project map[string]any, service string) (map[string]any, error) {
	switch s := project["services"].(type) {
	case map[string]any:
		if svc, ok := s[service].(map[string]any); ok {
			return svc, nil
		}
	case []any:
		for _, item := range s {
			if svc, ok := item.(map[string]any); ok && svc["name"] == service {
				return svc, nil
			}
		}
	}
	return nil, fmt.Errorf("the app has no service %q", service)
}

// withEnv returns the compose project with the service's environment
// variables set (keeping the form it had: map or list, and every other
// variable and setting as it was).
func withEnv(compose json.RawMessage, service string, set map[string]string) ([]byte, error) {
	var project map[string]any
	if err := json.Unmarshal(compose, &project); err != nil {
		return nil, err
	}
	svc, err := findService(project, service)
	if err != nil {
		return nil, err
	}
	switch e := svc["environment"].(type) {
	case []any:
		out := make([]any, 0, len(e)+len(set))
		done := map[string]bool{}
		for _, item := range e {
			s, _ := item.(string)
			k, _, _ := strings.Cut(s, "=")
			if v, ok := set[k]; ok {
				out = append(out, k+"="+v)
				done[k] = true
				continue
			}
			out = append(out, item)
		}
		for _, k := range slices.Sorted(mapsKeys(set)) {
			if !done[k] {
				out = append(out, k+"="+set[k])
			}
		}
		svc["environment"] = out
	default:
		m, _ := e.(map[string]any)
		if m == nil {
			m = map[string]any{}
		}
		for k, v := range set {
			m[k] = v
		}
		svc["environment"] = m
	}
	return json.Marshal(project)
}

func mapsKeys(m map[string]string) func(func(string) bool) {
	return func(yield func(string) bool) {
		for k := range m {
			if !yield(k) {
				return
			}
		}
	}
}

// parseServerArgs reads the modifiers out of SERVER_ARGS; rest is every
// other argument, kept as it was.
func parseServerArgs(args string) (s vhSettings, rest []string) {
	s.Modifiers = map[string]string{}
	s.Keys = []string{}
	f := strings.Fields(args)
	for i := 0; i < len(f); i++ {
		switch strings.ToLower(f[i]) {
		case "-preset":
			if i+1 < len(f) {
				s.Preset = strings.ToLower(f[i+1])
				i++
				continue
			}
		case "-modifier":
			if i+2 < len(f) {
				s.Modifiers[strings.ToLower(f[i+1])] = strings.ToLower(f[i+2])
				i += 2
				continue
			}
		case "-setkey":
			if i+1 < len(f) {
				s.Keys = append(s.Keys, strings.ToLower(f[i+1]))
				i++
				continue
			}
		}
		rest = append(rest, f[i])
	}
	return s, rest
}

// serverArgs writes s's modifiers after the other arguments.
func serverArgs(s vhSettings, rest []string) string {
	out := slices.Clone(rest)
	if s.Preset != "" {
		out = append(out, "-preset", s.Preset)
	}
	for _, k := range slices.Sorted(mapsKeys(s.Modifiers)) {
		if v := s.Modifiers[k]; v != "" {
			out = append(out, "-modifier", k, v)
		}
	}
	for _, k := range s.Keys {
		out = append(out, "-setkey", k)
	}
	return strings.Join(out, " ")
}

func (s vhSettings) check() error {
	switch {
	case !valheimWorld.MatchString(s.World):
		return fmt.Errorf("%w: the world name can use letters, digits, - and _ only (up to 32)", ErrInvalid)
	case s.Preset != "" && !slices.Contains(valheimPresets, s.Preset):
		return fmt.Errorf("%w: unknown preset %q", ErrInvalid, s.Preset)
	}
	for k, v := range s.Modifiers {
		if allowed, ok := valheimModifiers[k]; !ok || (v != "" && !slices.Contains(allowed, v)) {
			return fmt.Errorf("%w: unknown modifier %s %s", ErrInvalid, k, v)
		}
	}
	for _, k := range s.Keys {
		if !slices.Contains(valheimKeys, k) {
			return fmt.Errorf("%w: unknown setting %q", ErrInvalid, k)
		}
	}
	return nil
}

func settingsOf(env map[string]string) vhSettings {
	s, _ := parseServerArgs(env["SERVER_ARGS"])
	s.Mods = strings.EqualFold(env["BEPINEX"], "true")
	s.World = env["WORLD_NAME"]
	if s.World == "" {
		s.World = "Dedicated" // the image's default
	}
	return s
}

func (h *handlers) appCopies(srv Server) []appCopy {
	dir := filepath.Join(h.store.dir, "backups", srv.ID, "app")
	entries, _ := os.ReadDir(dir)
	out := []appCopy{}
	for _, e := range entries {
		c, err := jsonfile.Read[appCopy](filepath.Join(dir, e.Name()))
		if err == nil && backupID.MatchString(c.ID) {
			c.Compose = nil // the page doesn't need it
			out = append(out, c)
		}
	}
	slices.SortFunc(out, func(a, b appCopy) int { return b.At.Compare(a.At) })
	return out
}

// getValheimSettings shows the app's settings.
func (h *handlers) getValheimSettings(w http.ResponseWriter, r *http.Request) {
	srv, ok := h.server(w, r)
	if !ok {
		return
	}
	if srv.Game != GameValheim {
		httpx.WriteError(w, http.StatusNotFound, "not a Valheim server")
		return
	}
	v := vhSettingsView{History: h.appCopies(srv)}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	app, service, err := h.findApp(ctx, srv)
	if err == nil {
		var env map[string]string
		if env, err = composeEnv(app.Compose, service); err == nil {
			s := settingsOf(env)
			v.Available, v.App, v.Settings = true, app.Title, &s
		}
	}
	if err != nil {
		v.Hint = err.Error()
	}
	httpx.WriteJSON(w, http.StatusOK, v)
}

// putValheimSettings applies new settings: ZimaOS recreates the
// container (a restart). A copy of the old settings is kept first.
func (h *handlers) putValheimSettings(w http.ResponseWriter, r *http.Request) {
	srv, ok := h.server(w, r)
	if !ok {
		return
	}
	if srv.Game != GameValheim {
		httpx.WriteError(w, http.StatusNotFound, "not a Valheim server")
		return
	}
	var want vhSettings
	if err := httpx.DecodeJSON(w, r, &want); err != nil {
		return
	}
	if want.Modifiers == nil {
		want.Modifiers = map[string]string{}
	}
	if err := want.check(); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, strings.TrimPrefix(err.Error(), "invalid: "))
		return
	}
	h.applyApp(w, r, srv, func(compose json.RawMessage, service string) ([]byte, string, error) {
		env, err := composeEnv(compose, service)
		if err != nil {
			return nil, "", err
		}
		_, rest := parseServerArgs(env["SERVER_ARGS"])
		set := map[string]string{
			"BEPINEX":     fmt.Sprint(want.Mods),
			"WORLD_NAME":  want.World,
			"SERVER_ARGS": serverArgs(want, rest),
		}
		var changed []string
		old := settingsOf(env)
		if old.Mods != want.Mods {
			changed = append(changed, map[bool]string{true: "Turned mods on", false: "Turned mods off"}[want.Mods])
		}
		if old.World != want.World {
			changed = append(changed, "World: "+want.World)
		}
		if env["SERVER_ARGS"] != set["SERVER_ARGS"] && serverArgs(old, rest) != set["SERVER_ARGS"] {
			changed = append(changed, "Changed world modifiers")
		}
		if len(changed) == 0 {
			return nil, "", nil
		}
		out, err := withEnv(compose, service, set)
		return out, strings.Join(changed, "; "), err
	})
}

// postAppUndo applies a kept copy of the app's settings again.
func (h *handlers) postAppUndo(w http.ResponseWriter, r *http.Request) {
	srv, ok := h.server(w, r)
	if !ok {
		return
	}
	id := r.PathValue("copy")
	if !backupID.MatchString(id) {
		httpx.WriteError(w, http.StatusNotFound, "no such copy")
		return
	}
	c, err := jsonfile.Read[appCopy](filepath.Join(h.store.dir, "backups", srv.ID, "app", id+".json"))
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "no such copy")
		return
	}
	h.applyApp(w, r, srv, func(json.RawMessage, string) ([]byte, string, error) {
		return c.Compose, "Undid “" + c.Label + "”", nil
	})
}

// applyApp keeps a copy of the app's settings, then applies edit's
// result through ZimaOS. One server action at a time (busy), audited.
func (h *handlers) applyApp(w http.ResponseWriter, r *http.Request, srv Server, edit func(json.RawMessage, string) ([]byte, string, error)) {
	if running, ok := h.busy.begin(srv.ID, ActionRestart); !ok {
		httpx.WriteError(w, http.StatusConflict, srv.Name+" is already "+running.ing()+"; try again in a minute")
		return
	}
	defer h.busy.end(srv.ID)
	h.snap.setBusy(srv.ID, ActionRestart)
	defer h.snap.setBusy(srv.ID, "")
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Minute)
	defer cancel()
	app, service, err := h.findApp(ctx, srv)
	if err != nil {
		httpx.WriteError(w, http.StatusConflict, err.Error())
		return
	}
	compose, label, err := edit(app.Compose, service)
	if err != nil {
		httpx.WriteError(w, http.StatusBadGateway, "couldn't read the app's settings: "+err.Error())
		return
	}
	if compose == nil {
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"changed": []string{}})
		return
	}
	c := appCopy{ID: time.Now().Format("20060102-150405"), At: time.Now(), Label: label, App: app.ID, Compose: app.Compose}
	dir := filepath.Join(h.store.dir, "backups", srv.ID, "app")
	if err := jsonfile.Write(filepath.Join(dir, c.ID+".json"), c); err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "couldn't keep a copy of the settings, so nothing was changed")
		return
	}
	pruneCopies(dir)
	err = h.deploy.zima.Apply(ctx, app.ID, compose)
	h.audit().Record("settings", srv.ID, err == nil, label+errText(err))
	if err != nil {
		h.log.Warn("zimaos apply", "server", srv.ID, "err", err)
		httpx.WriteError(w, http.StatusBadGateway, "ZimaOS didn't take the new settings: "+err.Error())
		return
	}
	h.log.Info("valheim settings", "server", srv.ID, "app", app.ID, "change", label)
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"changed": []string{label}, "copy": c.ID})
}

// pruneCopies keeps the newest 30 copies.
func pruneCopies(dir string) {
	entries, _ := os.ReadDir(dir)
	var names []string
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".json") {
			names = append(names, e.Name())
		}
	}
	slices.Sort(names)
	for len(names) > keepBackups {
		os.Remove(filepath.Join(dir, names[0]))
		names = names[1:]
	}
}
