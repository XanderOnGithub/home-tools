package games

import (
	"bytes"
	"context"
	"crypto/sha1"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Modrinth is a small client for Modrinth's public API (decision #70):
// search projects for a Minecraft version and loader, look up installed
// files by their SHA-1, find updates, and download files, only from
// Modrinth's CDN and only when the hash matches. No account or token is
// needed; Modrinth allows 300 requests a minute per IP and asks for a
// User-Agent that names the app (no personal contact is sent).
//
//	GET  /v2/search?query&facets&index&offset&limit       facets: [[OR…],[OR…]] ANDed
//	GET  /v2/project/{id}/version?loaders=[…]&game_versions=[…]
//	GET  /v2/projects?ids=[…]
//	POST /v2/version_files          {hashes, algorithm}                         → hash → version
//	POST /v2/version_files/update   {hashes, algorithm, loaders, game_versions} → hash → newest version
type Modrinth struct {
	base   string // "https://api.modrinth.com/v2"; tests swap it
	cdn    string // the only host files and icons come from
	client *http.Client

	mu    sync.Mutex
	icons map[string]icon // icon URL → picture
}

const (
	modrinthUA      = "home-tools/1 (self-hosted game server manager)"
	modrinthTimeout = 15 * time.Second
	maxDownload     = 256 << 20 // the biggest mods are tens of MB
	maxIcon         = 512 << 10
	iconFresh       = 24 * time.Hour
	maxIcons        = 500
)

type icon struct {
	body    []byte // nil = failed
	mime    string
	fetched time.Time
}

func NewModrinth() *Modrinth {
	return &Modrinth{base: "https://api.modrinth.com/v2", cdn: "cdn.modrinth.com", client: &http.Client{Timeout: 2 * time.Minute}}
}

// MRHit is one search result.
type MRHit struct {
	ProjectID   string   `json:"project_id"`
	Slug        string   `json:"slug"`
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Author      string   `json:"author"`
	IconURL     string   `json:"icon_url"`
	Downloads   int      `json:"downloads"`
	Categories  []string `json:"display_categories"`
	ProjectType string   `json:"project_type"`
}

// MRVersion is one release of a project.
type MRVersion struct {
	ID            string    `json:"id"`
	ProjectID     string    `json:"project_id"`
	Name          string    `json:"name"`
	VersionNumber string    `json:"version_number"`
	VersionType   string    `json:"version_type"` // release | beta | alpha
	GameVersions  []string  `json:"game_versions"`
	Loaders       []string  `json:"loaders"`
	Published     time.Time `json:"date_published"`
	Files         []MRFile  `json:"files"`
	Dependencies  []struct {
		ProjectID string `json:"project_id"`
		VersionID string `json:"version_id"`
		Type      string `json:"dependency_type"` // required | optional | incompatible | embedded
	} `json:"dependencies"`
}

type MRFile struct {
	URL      string `json:"url"`
	Filename string `json:"filename"`
	Primary  bool   `json:"primary"`
	Size     int64  `json:"size"`
	Hashes   struct {
		SHA1   string `json:"sha1"`
		SHA512 string `json:"sha512"`
	} `json:"hashes"`
}

// primary is the version's main file (the first one when none is marked).
func (v MRVersion) primary() (MRFile, bool) {
	for _, f := range v.Files {
		if f.Primary {
			return f, true
		}
	}
	if len(v.Files) > 0 {
		return v.Files[0], true
	}
	return MRFile{}, false
}

// MRProject is what the pages show about a project.
type MRProject struct {
	ID          string `json:"id"`
	Slug        string `json:"slug"`
	Title       string `json:"title"`
	Description string `json:"description"`
	IconURL     string `json:"icon_url"`
	ProjectType string `json:"project_type"`
}

// ErrModrinth wraps Modrinth being unreachable or refusing, for a 502.
var ErrModrinth = errors.New("modrinth")

func jsonList(xs []string) string {
	b, _ := json.Marshal(xs)
	return string(b)
}

// Search finds projects. facets is ANDed groups of ORed "key:value".
func (m *Modrinth) Search(ctx context.Context, query string, facets [][]string, offset, limit int) ([]MRHit, int, error) {
	f, _ := json.Marshal(facets)
	q := url.Values{"query": {query}, "facets": {string(f)}, "offset": {strconv.Itoa(offset)}, "limit": {strconv.Itoa(limit)}}
	if query == "" {
		q.Set("index", "downloads") // nothing typed: the most used first
	}
	var body struct {
		Hits  []MRHit `json:"hits"`
		Total int     `json:"total_hits"`
	}
	if err := m.get(ctx, "/search?"+q.Encode(), &body); err != nil {
		return nil, 0, err
	}
	return body.Hits, body.Total, nil
}

// Versions lists a project's versions for these loaders and game versions, newest first.
func (m *Modrinth) Versions(ctx context.Context, project string, loaders, gameVersions []string) ([]MRVersion, error) {
	q := url.Values{"include_changelog": {"false"}}
	if len(loaders) > 0 {
		q.Set("loaders", jsonList(loaders))
	}
	if len(gameVersions) > 0 {
		q.Set("game_versions", jsonList(gameVersions))
	}
	var out []MRVersion
	err := m.get(ctx, "/project/"+url.PathEscape(project)+"/version?"+q.Encode(), &out)
	return out, err
}

// Projects looks up projects by ID.
func (m *Modrinth) Projects(ctx context.Context, ids []string) ([]MRProject, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	var out []MRProject
	err := m.get(ctx, "/projects?"+url.Values{"ids": {jsonList(ids)}}.Encode(), &out)
	return out, err
}

// ByHashes finds the versions files with these SHA-1s belong to (unknown
// files are missing from the map).
func (m *Modrinth) ByHashes(ctx context.Context, sha1s []string) (map[string]MRVersion, error) {
	out := map[string]MRVersion{}
	if len(sha1s) == 0 {
		return out, nil
	}
	err := m.post(ctx, "/version_files", map[string]any{"hashes": sha1s, "algorithm": "sha1"}, &out)
	return out, err
}

// Updates finds the newest version for each file, for these loaders and
// game versions (the same version when it's already the newest).
func (m *Modrinth) Updates(ctx context.Context, sha1s, loaders, gameVersions []string) (map[string]MRVersion, error) {
	out := map[string]MRVersion{}
	if len(sha1s) == 0 {
		return out, nil
	}
	body := map[string]any{"hashes": sha1s, "algorithm": "sha1", "loaders": loaders, "game_versions": gameVersions}
	err := m.post(ctx, "/version_files/update", body, &out)
	return out, err
}

// Download fetches a version's file from Modrinth's CDN and checks it
// against the hash Modrinth published (SHA-512, else SHA-1).
func (m *Modrinth) Download(ctx context.Context, f MRFile) ([]byte, error) {
	u, err := url.Parse(f.URL)
	if err != nil || u.Scheme != "https" || u.Host != m.cdn {
		return nil, fmt.Errorf("%w: refusing to download from %q", ErrModrinth, f.URL)
	}
	if f.Size > maxDownload {
		return nil, fmt.Errorf("%w: %s is too big (%d MB)", ErrModrinth, f.Filename, f.Size>>20)
	}
	body, err := m.fetch(ctx, f.URL, maxDownload)
	if err != nil {
		return nil, err
	}
	switch {
	case f.Hashes.SHA512 != "":
		sum := sha512.Sum512(body)
		if hex.EncodeToString(sum[:]) != strings.ToLower(f.Hashes.SHA512) {
			return nil, fmt.Errorf("%w: %s doesn't match its SHA-512", ErrModrinth, f.Filename)
		}
	case f.Hashes.SHA1 != "":
		sum := sha1.Sum(body)
		if hex.EncodeToString(sum[:]) != strings.ToLower(f.Hashes.SHA1) {
			return nil, fmt.Errorf("%w: %s doesn't match its SHA-1", ErrModrinth, f.Filename)
		}
	default:
		return nil, fmt.Errorf("%w: %s has no hash to check", ErrModrinth, f.Filename)
	}
	return body, nil
}

// Icon returns a project icon from Modrinth's CDN, cached a day, so
// browsers never call a third party (the CSP is 'self' only).
func (m *Modrinth) Icon(ctx context.Context, raw string) ([]byte, string, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host != m.cdn {
		return nil, "", errors.New("not a Modrinth icon")
	}
	m.mu.Lock()
	c, ok := m.icons[raw]
	m.mu.Unlock()
	if ok && time.Since(c.fetched) < iconFresh {
		if c.body == nil {
			return nil, "", errors.New("icon unavailable")
		}
		return c.body, c.mime, nil
	}
	body, err := m.fetch(ctx, raw, maxIcon)
	mime := http.DetectContentType(body)
	if err == nil && !strings.HasPrefix(mime, "image/") && !bytes.Contains(body[:min(len(body), 256)], []byte("<svg")) {
		err = errors.New("not an image")
	}
	if strings.Contains(string(body[:min(len(body), 256)]), "<svg") {
		mime = "image/svg+xml"
	}
	m.mu.Lock()
	if m.icons == nil || len(m.icons) >= maxIcons {
		m.icons = make(map[string]icon) // simple bound: start over
	}
	if err != nil {
		m.icons[raw] = icon{fetched: time.Now().Add(-iconFresh + time.Hour)} // retry in an hour
	} else {
		m.icons[raw] = icon{body: body, mime: mime, fetched: time.Now()}
	}
	m.mu.Unlock()
	return body, mime, err
}

func (m *Modrinth) get(ctx context.Context, path string, out any) error {
	ctx, cancel := context.WithTimeout(ctx, modrinthTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, m.base+path, nil)
	if err != nil {
		return err
	}
	return m.do(req, out)
}

func (m *Modrinth) post(ctx context.Context, path string, body, out any) error {
	ctx, cancel := context.WithTimeout(ctx, modrinthTimeout)
	defer cancel()
	b, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, m.base+path, bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	return m.do(req, out)
}

func (m *Modrinth) do(req *http.Request, out any) error {
	req.Header.Set("User-Agent", modrinthUA)
	req.Header.Set("Accept", "application/json")
	resp, err := m.client.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrModrinth, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return fmt.Errorf("%w: %v", ErrModrinth, err)
	}
	if resp.StatusCode == http.StatusNotFound {
		return fmt.Errorf("%w: not found", ErrModrinth)
	}
	if resp.StatusCode >= 300 {
		return fmt.Errorf("%w: %s %s answered %s", ErrModrinth, req.Method, req.URL.Path, resp.Status)
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("%w: unexpected answer: %v", ErrModrinth, err)
	}
	return nil
}

func (m *Modrinth) fetch(ctx context.Context, u string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", modrinthUA)
	resp, err := m.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrModrinth, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%w: GET %s: %s", ErrModrinth, u, resp.Status)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrModrinth, err)
	}
	if int64(len(body)) > limit {
		return nil, fmt.Errorf("%w: %s is too big", ErrModrinth, u)
	}
	return body, nil
}
