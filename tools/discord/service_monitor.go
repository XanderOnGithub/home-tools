package discord

import (
	"context"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/bwmarrin/discordgo"
)

type serviceKey struct {
	id string
	eu bool
}
type subscription struct {
	serviceKey
	user string
}
type serviceMonitor struct {
	rows    sync.Map // serviceKey → *cachedReport, bounded by the static catalog
	client  *http.Client
	mu      sync.Mutex
	watches map[subscription]time.Time
}
type cachedReport struct {
	sync.Mutex
	value report
}

func lookupProvider(id string) (provider, bool) {
	for _, p := range providers {
		if p.id == id {
			return p, true
		}
	}
	return provider{}, false
}
func (p provider) key(eu bool) serviceKey { return serviceKey{p.id, eu && p.eu != ""} }

var serviceClient = &http.Client{Timeout: 6 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func (m *serviceMonitor) check(ctx context.Context, p provider, eu bool) report {
	entry, _ := m.rows.LoadOrStore(p.key(eu), &cachedReport{})
	row := entry.(*cachedReport)
	// One request per feed even when a whole channel refreshes at once.
	row.Lock()
	defer row.Unlock()
	if time.Since(row.value.at) < time.Minute {
		return row.value
	}
	target := p.url
	if eu && p.eu != "" {
		target = p.eu
	}
	row.value = m.fetch(ctx, p.id, target, eu)
	row.value.details = clip(row.value.details, 900)
	row.value.summary = clip(row.value.summary, 60)
	row.value.at = time.Now()
	return row.value
}
func (m *serviceMonitor) fetch(ctx context.Context, id, url string, eu bool) report {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return report{}
	}
	req.Header.Set("User-Agent", "HomeTools-Discord/1.0 (+https://github.com/XanderOnGithub/home-tools)")
	client := m.client
	if client == nil {
		client = serviceClient
	}
	res, err := client.Do(req)
	if err != nil {
		return report{}
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return report{}
	}
	const limit = 2 << 20
	data, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil || len(data) > limit {
		return report{}
	}
	return decodeReport(id, eu, data, time.Now())
}

func (b *Bot) loadServices(d *draft) {
	// Copy on refresh. Share uses the exact snapshot the person previewed.
	items := providers
	if p, ok := lookupProvider(d.service); ok {
		items = []provider{p}
	}
	rows := make([]report, len(items))
	var wg sync.WaitGroup
	for j, p := range items {
		wg.Go(func() { rows[j] = b.monitor.check(context.Background(), p, d.eu) })
	}
	wg.Wait()
	d.reports = rows
}

// Watches are single-use, ephemeral and scoped to a provider's actual region.
func (m *serviceMonitor) watch(k subscription, action string, now time.Time) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.watches == nil {
		m.watches = make(map[subscription]time.Time)
	}
	if action == "unwatch" {
		delete(m.watches, k)
	}
	if action == "watch" {
		m.watches[k] = now.Add(6 * time.Hour)
	}
	return m.watches[k].After(now)
}

func (m *serviceMonitor) pending(now time.Time) []serviceKey {
	m.mu.Lock()
	defer m.mu.Unlock()
	seen := map[serviceKey]bool{}
	var keys []serviceKey
	for k, until := range m.watches {
		if !until.After(now) {
			delete(m.watches, k)
			continue
		}
		if !seen[k.serviceKey] {
			keys = append(keys, k.serviceKey)
			seen[k.serviceKey] = true
		}
	}
	return keys
}

func (m *serviceMonitor) resolved(key serviceKey, r report, now time.Time) []string {
	if r.state != clearFeed {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	var users []string
	for sub, until := range m.watches {
		if sub.serviceKey == key {
			if until.After(now) {
				users = append(users, sub.user)
			}
			delete(m.watches, sub)
		}
	}
	return users
}

func (b *Bot) runWatches(ctx context.Context) {
	timer := time.NewTicker(time.Minute)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			for _, k := range b.monitor.pending(b.now()) {
				p, ok := lookupProvider(k.id)
				if !ok {
					continue
				}
				r := b.monitor.check(ctx, p, k.eu)
				for _, user := range b.monitor.resolved(k, r, b.now()) {
					ch, err := b.sess.UserChannelCreate(user, discordgo.WithContext(ctx))
					if err == nil {
						_, err = b.sess.ChannelMessageSendComplex(ch.ID, &discordgo.MessageSend{Content: p.name + " (" + p.scope(k.eu) + ") no longer lists an active issue. Check `/status` for details.", AllowedMentions: noPings}, discordgo.WithContext(ctx), discordgo.WithRestRetries(0))
					}
					if err != nil {
						b.log.Warn("Discord recovery DM unavailable", "service", p.id)
					}
				}
			}
		}
	}
}
