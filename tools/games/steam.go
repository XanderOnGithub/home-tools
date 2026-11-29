package games

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Steam names and pictures for Valheim's admin, ban and permitted lists,
// which hold only SteamID64s. Looked up by this server on Steam's public
// profile page (`?xml=1`, no API key) and cached, so browsers only ever
// talk to us, like Minecraft's heads (#40). A private profile still has a
// name and picture; an ID with no account gets neither.

const (
	steamFresh   = 24 * time.Hour
	steamRetry   = 1 * time.Hour
	steamTimeout = 5 * time.Second
	steamMaxBody = 1 << 20   // profile XML is a few KB
	steamMaxPic  = 512 << 10 // a 64 px avatar is a few KB
	steamMaxKeep = 500
)

// steamVanity is a custom profile URL name (steamcommunity.com/id/<name>).
var steamVanity = regexp.MustCompile(`^[A-Za-z0-9_-]{2,32}$`)

type steam struct {
	client *http.Client
	base   string                 // "https://steamcommunity.com/"; tests swap it
	picOK  func(host string) bool // where avatars may come from; tests swap it

	mu    sync.Mutex
	cache map[string]steamProfile // SteamID64 → profile
}

type steamProfile struct {
	Name    string
	picURL  string
	pic     []byte
	fetched time.Time
	failed  bool
}

func newSteam() *steam {
	return &steam{client: &http.Client{Timeout: steamTimeout}, base: "https://steamcommunity.com/", picOK: steamImageHost}
}

// steamXML is the part of the profile page we read.
type steamXML struct {
	ID64   string `xml:"steamID64"`
	Name   string `xml:"steamID"`
	Avatar string `xml:"avatarMedium"`
	Error  string `xml:"error"`
}

var errNoSteamProfile = errors.New("no Steam profile")

// fetch reads one profile page: by ID ("profiles/<id>") or by custom URL
// name ("id/<name>").
func (s *steam) fetch(ctx context.Context, path string) (steamXML, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.base+path+"?xml=1", nil)
	if err != nil {
		return steamXML{}, err
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return steamXML{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return steamXML{}, fmt.Errorf("steam: %s", resp.Status)
	}
	var p steamXML
	if err := xml.NewDecoder(io.LimitReader(resp.Body, steamMaxBody)).Decode(&p); err != nil {
		return steamXML{}, fmt.Errorf("steam: %w", err)
	}
	if p.Error != "" || !steamID64.MatchString(p.ID64) {
		return steamXML{}, errNoSteamProfile
	}
	p.Name = strings.TrimSpace(p.Name)
	return p, nil
}

// profile returns id's name (cached), or an empty profile when Steam
// doesn't know it or can't be reached.
func (s *steam) profile(ctx context.Context, id string) steamProfile {
	s.mu.Lock()
	c, ok := s.cache[id]
	s.mu.Unlock()
	if ok && (time.Since(c.fetched) < steamFresh && !c.failed || c.failed && time.Since(c.fetched) < steamRetry) {
		return c
	}
	p, err := s.fetch(ctx, "profiles/"+id)
	c = steamProfile{Name: p.Name, picURL: p.Avatar, fetched: time.Now(), failed: err != nil}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cache == nil || len(s.cache) >= steamMaxKeep {
		s.cache = map[string]steamProfile{} // simple: start over rather than track age
	}
	s.cache[id] = c
	return c
}

// names looks up every id at once, waiting at most until ctx is done;
// ids that didn't answer in time get no name this time.
func (s *steam) names(ctx context.Context, ids []string) map[string]string {
	out := make(map[string]string, len(ids))
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, id := range ids {
		wg.Go(func() {
			if p := s.profile(ctx, id); p.Name != "" {
				mu.Lock()
				out[id] = p.Name
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	return out
}

// resolve turns what someone pasted into a SteamID64: the ID itself, a
// profile link (…/profiles/<id> or …/id/<name>), or a custom URL name.
func (s *steam) resolve(ctx context.Context, q string) (id, name string, err error) {
	q = strings.TrimSpace(q)
	q = strings.TrimPrefix(q, "Steam_")
	if u, perr := url.Parse(q); perr == nil && u.Host != "" {
		if h := u.Hostname(); h != "steamcommunity.com" && !strings.HasSuffix(h, ".steamcommunity.com") {
			return "", "", fmt.Errorf("%w: not a Steam profile link", ErrInvalid)
		}
		parts := strings.Split(strings.Trim(u.Path, "/"), "/")
		if len(parts) < 2 || (parts[0] != "profiles" && parts[0] != "id") {
			return "", "", fmt.Errorf("%w: not a Steam profile link", ErrInvalid)
		}
		q = parts[1]
	}
	if steamID64.MatchString(q) {
		return q, s.profile(ctx, q).Name, nil
	}
	if !steamVanity.MatchString(q) {
		return "", "", fmt.Errorf("%w: paste a Steam profile link or a SteamID64 (17 digits starting with 7656119)", ErrInvalid)
	}
	p, err := s.fetch(ctx, "id/"+q)
	if err != nil {
		return "", "", err
	}
	return p.ID64, p.Name, nil
}

// picture returns id's 64 px avatar, from Steam's image servers only.
func (s *steam) picture(ctx context.Context, id string) ([]byte, error) {
	p := s.profile(ctx, id)
	if p.pic != nil {
		return p.pic, nil
	}
	if p.failed || p.picURL == "" {
		return nil, errNoSteamProfile
	}
	u, err := url.Parse(p.picURL)
	if err != nil || u.Scheme != "https" || !s.picOK(u.Hostname()) {
		return nil, fmt.Errorf("steam: unexpected avatar host in %q", p.picURL)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("steam avatar: %s", resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, steamMaxPic+1))
	if err != nil {
		return nil, err
	}
	if len(data) > steamMaxPic {
		return nil, errors.New("steam avatar too big")
	}
	s.mu.Lock()
	if c, ok := s.cache[id]; ok {
		c.pic = data
		s.cache[id] = c
	}
	s.mu.Unlock()
	return data, nil
}

// steamImageHost: Steam's avatar CDNs (avatars.steamstatic.com,
// avatars.akamai.steamstatic.com, avatars.cloudflare.steamstatic.com…).
func steamImageHost(host string) bool {
	return host == "steamcdn-a.akamaihd.net" || strings.HasSuffix(host, ".steamstatic.com")
}

// steamClient makes the client the handlers use; tests swap it for a fake.
var steamClient = newSteam
