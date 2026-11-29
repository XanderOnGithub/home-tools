package games

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// ZimaOS talks to ZimaOS's app management service (decision #66), the same
// HTTP API its own dashboard uses, so servers Home Tools creates are real
// ZimaOS apps: listed, started, stopped and removable there too. ZimaOS is
// built on CasaOS and keeps its API:
//
//	POST   /v1/users/login                       {"username","password"} → data.token.access_token (3 h)
//	GET    /v2/app_management/compose            installed apps by ID
//	POST   /v2/app_management/compose            install from a compose file (application/yaml)
//	       ?dry_run=true                         only validate
//	       ?check_port_conflict=true             refuse ports another app uses
//	PUT    /v2/app_management/compose/{id}       apply new settings (recreates the containers)
//	DELETE /v2/app_management/compose/{id}       uninstall
//	       ?delete_config_folder=false           keep the app's data folder
//
// The token goes in the Authorization header as is (no "Bearer"). Install
// and uninstall answer before the work is done; the container shows up in
// Docker once ZimaOS has pulled the image (deploy.go waits for it).
// Spec: IceWhaleTech/CasaOS-AppManagement api/app_management/openapi.yaml.
type ZimaOS struct {
	base     string // "http://host.docker.internal"
	username string
	password string
	client   *http.Client

	mu    sync.Mutex
	token string
	// After a failed sign-in, no new attempt until retryAt: ZimaOS locks
	// out an account after too many logins ("Too many login requests"),
	// and every page load would otherwise try again.
	failed  error
	retryAt time.Time
	now     func() time.Time // time.Now; tests replace it
}

// signInBackoff is how long a failed sign-in is remembered. Credentials
// only change when the app restarts (with fresh state), so retrying sooner
// can only add to ZimaOS's lockout.
const signInBackoff = 2 * time.Minute

// NewZimaOS returns a client for the ZimaOS at base that signs in with
// username and password (a ZimaOS account, the one you use on its dashboard).
func NewZimaOS(base, username, password string) *ZimaOS {
	return &ZimaOS{
		base: strings.TrimRight(base, "/"), username: username, password: password,
		client: &http.Client{Timeout: 60 * time.Second}, // install validates and checks ports first
		now:    time.Now,
	}
}

// ErrZimaOSAuth means ZimaOS refused the username or password.
var ErrZimaOSAuth = errors.New("ZimaOS refused the sign-in; check ZIMAOS_USERNAME and ZIMAOS_PASSWORD (in the compose file, write a $ in the password as $$)")

// ZimaApp is an installed ZimaOS app, as far as Home Tools cares.
type ZimaApp struct {
	ID     string // the app's (compose project's) name
	Title  string // its title on the ZimaOS dashboard
	Status string // "running", "exited", …
	// Services: each container's name and image.
	Services []ZimaService
	// Compose is the app's compose project as ZimaOS sent it (JSON), for
	// changing its settings (appsettings.go).
	Compose json.RawMessage
}

type ZimaService struct {
	Name      string
	Container string // container_name, or "" when Docker picks it
	Image     string
}

// Apps lists every installed app.
func (z *ZimaOS) Apps(ctx context.Context) ([]ZimaApp, error) {
	var body struct {
		Data map[string]struct {
			Status    string          `json:"status"`
			Compose   json.RawMessage `json:"compose"`
			StoreInfo struct {
				Title map[string]string `json:"title"`
			} `json:"store_info"`
		} `json:"data"`
	}
	if err := z.call(ctx, http.MethodGet, "/v2/app_management/compose", "", nil, &body); err != nil {
		return nil, err
	}
	out := make([]ZimaApp, 0, len(body.Data))
	for id, app := range body.Data {
		a := ZimaApp{ID: id, Status: app.Status, Services: composeServices(app.Compose), Compose: app.Compose}
		a.Title = app.StoreInfo.Title["custom"]
		if a.Title == "" {
			a.Title = app.StoreInfo.Title["en_us"]
		}
		if a.Title == "" {
			a.Title = id
		}
		out = append(out, a)
	}
	return out, nil
}

// composeServices reads services out of a compose project as ZimaOS sends
// it. Depending on the compose library version, services are a map by
// name or a list with a "name" field; both are handled.
func composeServices(raw json.RawMessage) []ZimaService {
	type service struct {
		Name          string `json:"name"`
		ContainerName string `json:"container_name"`
		Image         string `json:"image"`
	}
	var asMap struct {
		Services map[string]service `json:"services"`
	}
	var asList struct {
		Services []service `json:"services"`
	}
	var list []service
	if json.Unmarshal(raw, &asMap) == nil && asMap.Services != nil {
		for name, s := range asMap.Services {
			if s.Name == "" {
				s.Name = name
			}
			list = append(list, s)
		}
	} else if json.Unmarshal(raw, &asList) == nil {
		list = asList.Services
	}
	out := make([]ZimaService, len(list))
	for i, s := range list {
		out[i] = ZimaService{Name: s.Name, Container: s.ContainerName, Image: s.Image}
	}
	return out
}

// Install installs the compose app. With dryRun ZimaOS only checks it
// (compose rules and, like a real install, port conflicts).
func (z *ZimaOS) Install(ctx context.Context, compose []byte, dryRun bool) error {
	q := url.Values{"dry_run": {fmt.Sprint(dryRun)}, "check_port_conflict": {"true"}}
	return z.call(ctx, http.MethodPost, "/v2/app_management/compose?"+q.Encode(), "application/yaml", compose, nil)
}

// Apply replaces an installed app's compose project (its settings).
// ZimaOS recreates the app's containers right away: a restart.
func (z *ZimaOS) Apply(ctx context.Context, id string, compose []byte) error {
	return z.call(ctx, http.MethodPut, "/v2/app_management/compose/"+url.PathEscape(id), "application/yaml", compose, nil)
}

// Uninstall removes the app; deleteData also deletes its data folder.
func (z *ZimaOS) Uninstall(ctx context.Context, id string, deleteData bool) error {
	q := url.Values{"delete_config_folder": {fmt.Sprint(deleteData)}}
	return z.call(ctx, http.MethodDelete, "/v2/app_management/compose/"+url.PathEscape(id)+"?"+q.Encode(), "", nil, nil)
}

// call sends one request with the token, signing in first if there's
// none and once more if it expired (401). out may be nil.
func (z *ZimaOS) call(ctx context.Context, method, path, contentType string, body []byte, out any) error {
	for attempt := 0; ; attempt++ {
		token, err := z.signIn(ctx, attempt > 0)
		if err != nil {
			return err
		}
		req, err := http.NewRequestWithContext(ctx, method, z.base+path, bytes.NewReader(body))
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", token)
		req.Header.Set("Accept", "application/json")
		if contentType != "" {
			req.Header.Set("Content-Type", contentType)
		}
		resp, err := z.client.Do(req)
		if err != nil {
			return fmt.Errorf("zimaos %s %s: %w", method, path, err)
		}
		if resp.StatusCode == http.StatusUnauthorized && attempt == 0 {
			resp.Body.Close()
			continue // the token expired: sign in again, once
		}
		defer resp.Body.Close()
		return decodeZima(resp, out)
	}
}

// signIn returns the current token, or signs in for a new one when there's
// none or fresh is set.
func (z *ZimaOS) signIn(ctx context.Context, fresh bool) (string, error) {
	z.mu.Lock()
	defer z.mu.Unlock()
	if z.token != "" && !fresh {
		return z.token, nil
	}
	if z.failed != nil && z.now().Before(z.retryAt) {
		wait := z.retryAt.Sub(z.now()).Round(time.Second)
		return "", fmt.Errorf("%w; trying again in %s", z.failed, wait)
	}
	token, err := z.login(ctx)
	if err != nil {
		z.token, z.failed, z.retryAt = "", err, z.now().Add(signInBackoff)
		return "", err
	}
	z.token, z.failed = token, nil
	return token, nil
}

// login asks ZimaOS for a new token.
func (z *ZimaOS) login(ctx context.Context) (string, error) {
	creds, _ := json.Marshal(map[string]string{"username": z.username, "password": z.password})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, z.base+"/v1/users/login", bytes.NewReader(creds))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := z.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("zimaos sign-in: %w", err)
	}
	defer resp.Body.Close()
	var body struct {
		Data struct {
			Token struct {
				AccessToken string `json:"access_token"`
			} `json:"token"`
		} `json:"data"`
	}
	err = decodeZima(resp, &body)
	var ze *ZimaError
	if errors.As(err, &ze) && ze.Status == http.StatusTooManyRequests || errors.As(err, &ze) && strings.Contains(strings.ToLower(ze.Message), "too many") {
		return "", fmt.Errorf("ZimaOS has paused sign-ins after too many attempts (%s); wait a few minutes", ze.Message)
	}
	if errors.As(err, &ze) && ze.Status < 500 {
		// Keep ZimaOS's own words ("user does not exist", "password error"):
		// they say which of the two is wrong.
		return "", fmt.Errorf("%w (ZimaOS said %d: %s)", ErrZimaOSAuth, ze.Status, ze.Message)
	}
	if err != nil {
		return "", fmt.Errorf("zimaos sign-in: %w", err)
	}
	if body.Data.Token.AccessToken == "" {
		return "", fmt.Errorf("%w (ZimaOS answered without a token)", ErrZimaOSAuth)
	}
	return body.Data.Token.AccessToken, nil
}

// ZimaError is ZimaOS refusing a request, with its own message (and, for
// a compose file it doesn't accept, what's wrong with it).
type ZimaError struct {
	Status  int
	Message string
}

func (e *ZimaError) Error() string {
	return fmt.Sprintf("ZimaOS answered %d: %s", e.Status, e.Message)
}

// decodeZima reads ZimaOS's answer: {"message": "...", "data": ...}. A
// status of 300 or more becomes a *ZimaError with its message and data.
func decodeZima(resp *http.Response, out any) error {
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return fmt.Errorf("zimaos: reading the answer: %w", err)
	}
	if resp.StatusCode >= 300 {
		var e struct {
			Message string          `json:"message"`
			Data    json.RawMessage `json:"data"`
		}
		_ = json.Unmarshal(raw, &e)
		msg := e.Message
		if d := strings.TrimSpace(string(e.Data)); d != "" && d != "null" && d != `""` {
			msg += " (" + d + ")"
		}
		if msg == "" {
			msg = http.StatusText(resp.StatusCode)
		}
		return &ZimaError{Status: resp.StatusCode, Message: msg}
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("zimaos: unexpected answer: %w", err)
	}
	return nil
}
