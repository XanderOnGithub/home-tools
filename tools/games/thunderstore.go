package games

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

// Thunderstore is the Valheim mod site r2modman and Thunderstore Mod
// Manager use (phase 3). Its v1 API has no search: one listing of every
// package in the community, a large JSON array. It's read as a stream,
// keeping only a short summary of each package's newest version (a few
// MB for Valheim's thousands of mods), and refreshed at most every six
// hours, only when someone searches. Downloads and icons come only from
// thunderstore.io and its subdomains (gcdn.thunderstore.io), fetched by
// this server, so browsers never call it.
type Thunderstore struct {
	base   string // "https://thunderstore.io/"
	client *http.Client
	hostOK func(host string) bool // where downloads and icons may come from; tests swap it

	mu      sync.Mutex
	index   []TSPackage
	byName  map[string]int // full_name → index position
	fetched time.Time
	loading chan struct{} // non-nil while a refresh runs; closed when done
	loadErr error

	iconMu sync.Mutex
	icons  map[string]icon
}

const (
	tsCommunity = "valheim"
	tsFresh     = 6 * time.Hour
	tsTimeout   = 2 * time.Minute // the full listing is tens of MB
	tsMaxList   = 512 << 20
	tsMaxDesc   = 240
)

// ErrThunderstore wraps failures talking to Thunderstore (answered as 502).
var ErrThunderstore = errors.New("thunderstore")

// The packages a Valheim server already has or mustn't get: BepInEx comes
// with the server image (BEPINEX=true), and installing the pack would
// fight it.
var tsBuiltIn = map[string]bool{"denikson-BepInExPack_Valheim": true}

func NewThunderstore() *Thunderstore {
	t := &Thunderstore{
		base:   "https://thunderstore.io/",
		hostOK: func(h string) bool { return h == "thunderstore.io" || strings.HasSuffix(h, ".thunderstore.io") },
	}
	t.client = &http.Client{
		Timeout: tsTimeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) > 5 || req.URL.Scheme != "https" || !t.hostOK(req.URL.Hostname()) {
				return fmt.Errorf("%w: refusing redirect to %s", ErrThunderstore, req.URL.Host)
			}
			return nil
		},
	}
	return t
}

// TSPackage is what Home Tools keeps of one package: its newest version.
type TSPackage struct {
	FullName    string    `json:"full_name"` // "Owner-Name", the ID
	Owner       string    `json:"owner"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Icon        string    `json:"icon,omitempty"`
	Version     string    `json:"version"`
	Downloads   int64     `json:"downloads"` // every version's together
	Updated     time.Time `json:"updated"`
	Categories  []string  `json:"categories"`
	// Dependencies are "Owner-Name-1.2.3".
	Dependencies []string `json:"dependencies"`
	URL          string   `json:"url"`
	Deprecated   bool     `json:"deprecated,omitempty"`
	download     string
	nsfw         bool
}

// tsListed is one entry of the v1 listing, as far as we read it.
type tsListed struct {
	FullName    string    `json:"full_name"`
	Owner       string    `json:"owner"`
	Name        string    `json:"name"`
	PackageURL  string    `json:"package_url"`
	DateUpdated time.Time `json:"date_updated"`
	Deprecated  bool      `json:"is_deprecated"`
	NSFW        bool      `json:"has_nsfw_content"`
	Categories  []string  `json:"categories"`
	Versions    []struct {
		Description  string   `json:"description"`
		Icon         string   `json:"icon"`
		Version      string   `json:"version_number"`
		Dependencies []string `json:"dependencies"`
		DownloadURL  string   `json:"download_url"`
		Downloads    int64    `json:"downloads"`
		Active       *bool    `json:"is_active"`
	} `json:"versions"`
}

// summary keeps the newest active version (the listing has newest first).
func (l tsListed) summary() (TSPackage, bool) {
	p := TSPackage{FullName: l.FullName, Owner: l.Owner, Name: l.Name, URL: l.PackageURL, Updated: l.DateUpdated,
		Categories: nonNil(l.Categories), Deprecated: l.Deprecated, nsfw: l.NSFW}
	found := false
	for _, v := range l.Versions {
		p.Downloads += v.Downloads
		if found || (v.Active != nil && !*v.Active) {
			continue
		}
		found = true
		p.Version, p.Icon, p.download = v.Version, v.Icon, v.DownloadURL
		p.Dependencies = nonNil(v.Dependencies)
		p.Description = v.Description
		if r := []rune(p.Description); len(r) > tsMaxDesc {
			p.Description = string(r[:tsMaxDesc-1]) + "…"
		}
	}
	return p, found && tsPackageName.MatchString(p.FullName)
}

// load returns the package index, refreshing it when it's stale. Only one
// refresh runs at a time; others wait for it. A failed refresh keeps the
// old index if there is one.
func (t *Thunderstore) load(ctx context.Context) ([]TSPackage, error) {
	t.mu.Lock()
	if t.index != nil && time.Since(t.fetched) < tsFresh {
		idx := t.index
		t.mu.Unlock()
		return idx, nil
	}
	if t.loading == nil {
		t.loading = make(chan struct{})
		go t.refresh()
	}
	wait := t.loading
	t.mu.Unlock()
	select {
	case <-wait:
	case <-ctx.Done():
		return nil, fmt.Errorf("%w: still loading the mod list, try again in a moment", ErrThunderstore)
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.index == nil {
		return nil, t.loadErr
	}
	return t.index, nil
}

func (t *Thunderstore) refresh() {
	idx, err := t.fetchIndex()
	t.mu.Lock()
	defer t.mu.Unlock()
	if err == nil {
		t.index, t.fetched = idx, time.Now()
		t.byName = make(map[string]int, len(idx))
		for i, p := range idx {
			t.byName[p.FullName] = i
		}
	} else if t.index != nil {
		t.fetched = time.Now().Add(-tsFresh + 10*time.Minute) // keep the old list, retry in 10 minutes
	}
	t.loadErr = err
	close(t.loading)
	t.loading = nil
}

// fetchIndex streams the listing, decoding one package at a time.
func (t *Thunderstore) fetchIndex() ([]TSPackage, error) {
	ctx, cancel := context.WithTimeout(context.Background(), tsTimeout)
	defer cancel()
	resp, err := t.get(ctx, t.base+"c/"+tsCommunity+"/api/v1/package/")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	dec := json.NewDecoder(io.LimitReader(resp.Body, tsMaxList))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('[') {
		return nil, fmt.Errorf("%w: unexpected listing", ErrThunderstore)
	}
	var out []TSPackage
	for dec.More() {
		var l tsListed
		if err := dec.Decode(&l); err != nil {
			return nil, fmt.Errorf("%w: reading the listing: %v", ErrThunderstore, err)
		}
		if p, ok := l.summary(); ok {
			out = append(out, p)
		}
	}
	return out, nil
}

func (t *Thunderstore) get(ctx context.Context, raw string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", modrinthUA) // the same generic one: no names, no contact details
	resp, err := t.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrThunderstore, err)
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("%w: %s", ErrThunderstore, resp.Status)
	}
	return resp, nil
}

// Package returns the newest version of fullName ("Owner-Name").
func (t *Thunderstore) Package(ctx context.Context, fullName string) (TSPackage, bool, error) {
	if _, err := t.load(ctx); err != nil {
		return TSPackage{}, false, err
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	i, ok := t.byName[fullName]
	if !ok {
		return TSPackage{}, false, nil
	}
	return t.index[i], true, nil
}

// Search finds packages by name, owner or description: names that match
// first, then the most downloaded. No query = the most downloaded.
// Deprecated, NSFW, modpacks and BepInEx itself are left out.
func (t *Thunderstore) Search(ctx context.Context, q string, offset, limit int) ([]TSPackage, int, error) {
	idx, err := t.load(ctx)
	if err != nil {
		return nil, 0, err
	}
	words := strings.Fields(strings.ToLower(q))
	type hit struct {
		p     TSPackage
		named bool
	}
	var hits []hit
	for _, p := range idx {
		if p.Deprecated || p.nsfw || tsBuiltIn[p.FullName] || slices.Contains(p.Categories, "Modpacks") {
			continue
		}
		name := strings.ToLower(p.Name + " " + p.Owner)
		hay := name + " " + strings.ToLower(p.Description)
		ok, named := true, len(words) > 0
		for _, w := range words {
			if !strings.Contains(hay, w) {
				ok = false
				break
			}
			if !strings.Contains(name, w) {
				named = false
			}
		}
		if ok {
			hits = append(hits, hit{p, named})
		}
	}
	slices.SortStableFunc(hits, func(a, b hit) int {
		if a.named != b.named {
			if a.named {
				return -1
			}
			return 1
		}
		return int(min(max(b.p.Downloads-a.p.Downloads, -1), 1))
	})
	total := len(hits)
	out := []TSPackage{}
	for i := offset; i < total && len(out) < limit; i++ {
		out = append(out, hits[i].p)
	}
	return out, total, nil
}

// Download fetches a package's zip, from Thunderstore only.
func (t *Thunderstore) Download(ctx context.Context, p TSPackage) ([]byte, error) {
	u, err := url.Parse(p.download)
	if err != nil || u.Scheme != "https" || !t.hostOK(u.Hostname()) {
		return nil, fmt.Errorf("%w: refusing to download from %q", ErrThunderstore, p.download)
	}
	resp, err := t.get(ctx, u.String())
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxDownload+1))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrThunderstore, err)
	}
	if len(body) > maxDownload {
		return nil, fmt.Errorf("%w: %s is too big", ErrThunderstore, p.FullName)
	}
	return body, nil
}

// Icon returns a package icon, cached a day (failures an hour).
func (t *Thunderstore) Icon(ctx context.Context, raw string) ([]byte, string, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || !t.hostOK(u.Hostname()) {
		return nil, "", errors.New("not a Thunderstore icon")
	}
	t.iconMu.Lock()
	c, ok := t.icons[raw]
	t.iconMu.Unlock()
	if ok && time.Since(c.fetched) < iconFresh {
		if c.body == nil {
			return nil, "", errors.New("icon unavailable")
		}
		return c.body, c.mime, nil
	}
	var body []byte
	resp, err := t.get(ctx, raw)
	if err == nil {
		body, err = io.ReadAll(io.LimitReader(resp.Body, maxIcon))
		resp.Body.Close()
	}
	mime := http.DetectContentType(body)
	if err == nil && !strings.HasPrefix(mime, "image/") {
		err = errors.New("not an image")
	}
	t.iconMu.Lock()
	if t.icons == nil || len(t.icons) >= maxIcons {
		t.icons = make(map[string]icon)
	}
	if err != nil {
		t.icons[raw] = icon{fetched: time.Now().Add(-iconFresh + time.Hour)}
	} else {
		t.icons[raw] = icon{body: body, mime: mime, fetched: time.Now()}
	}
	t.iconMu.Unlock()
	return body, mime, err
}

// tsPackageName is a Thunderstore full name, "Owner-Name": safe as a
// folder name (no slashes, no leading dot).
var tsPackageName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,63}-[A-Za-z0-9_]{1,128}$`)

// tsDependency splits "Owner-Name-1.2.3" into "Owner-Name" and "1.2.3".
func tsDependency(dep string) (fullName, version string, ok bool) {
	i := strings.LastIndexByte(dep, '-')
	if i <= 0 {
		return "", "", false
	}
	fullName, version = dep[:i], dep[i+1:]
	return fullName, version, tsPackageName.MatchString(fullName)
}

// thunderstoreClient makes the client the handlers use; tests swap it.
var thunderstoreClient = NewThunderstore
