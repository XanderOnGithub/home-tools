// Command home-tools is the single server binary. It loads config, mounts each
// tool (tools/<name>) under its hostname, and serves API + embedded SPAs.
//
//	go run ./cmd/home-tools -addr :8080 -data data            # route by subdomain
//	go run ./cmd/home-tools -tool fitness                     # local dev: one tool on every host
//
// The Discord bot's token comes from the DISCORD_TOKEN environment
// variable (a secret: never a flag, which shows up in `ps`). TZ sets the
// local time zone (e.g. America/New_York); unset = UTC. DOMAIN (or
// -domain) is the domain the tools live under; only <tool>.<DOMAIN> is
// served (decision #48: DNS rebinding). OLLAMA_URL turns on the chat
// tool (decision #74), OLLAMA_MODEL picks its model.
package main

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"
	// Time zone data built in: the runtime image (distroless) has none, so
	// without it TZ=America/New_York would silently fall back to UTC and
	// "midnight" (the bot's persona, its poll times) would be UTC's.
	_ "time/tzdata"

	"github.com/XanderOnGithub/home-tools/internal/hostroute"
	"github.com/XanderOnGithub/home-tools/internal/httpx"
	"github.com/XanderOnGithub/home-tools/internal/users"
	"github.com/XanderOnGithub/home-tools/tools/chat"
	"github.com/XanderOnGithub/home-tools/tools/discord"
	"github.com/XanderOnGithub/home-tools/tools/fitness"
	"github.com/XanderOnGithub/home-tools/tools/games"
	chatweb "github.com/XanderOnGithub/home-tools/web/apps/chat"
	discordweb "github.com/XanderOnGithub/home-tools/web/apps/discord"
	fitnessweb "github.com/XanderOnGithub/home-tools/web/apps/fitness"
	gamesweb "github.com/XanderOnGithub/home-tools/web/apps/games"
	toolsweb "github.com/XanderOnGithub/home-tools/web/apps/tools"
)

// version is the build, set by the image build (-ldflags "-X
// main.version=<commit>"), so the log and /healthz say which one runs.
var version = "dev"

// config is everything the command line sets.
type config struct {
	addr     string // listen address
	domain   string // only serve <tool>.<domain>; "" = any domain (local dev)
	dataDir  string // one subfolder per tool
	tool     string // serve only this tool (local dev); "" = route by subdomain
	docker   string // Docker API socket for games (the socket proxy's); "" = none
	games    string // games API base URL for the Discord bot; "" = this server
	toolsURL string // the other tools' API for the chat; "" = this server
}

func main() {
	var cfg config
	flag.StringVar(&cfg.addr, "addr", ":8080", "listen address")
	flag.StringVar(&cfg.dataDir, "data", "data", "data folder (one subfolder per tool)")
	flag.StringVar(&cfg.domain, "domain", os.Getenv("DOMAIN"), "the domain the tools live under (default $DOMAIN); only <tool>.<domain> is served, empty = any (local dev)")
	flag.StringVar(&cfg.tool, "tool", "", "serve only this tool, on every host (local dev: localhost has no subdomain); empty = route by subdomain")
	flag.StringVar(&cfg.docker, "docker", "", "Docker API unix socket for the games tool (the socket proxy's); empty = games can't see or control servers")
	flag.StringVar(&cfg.games, "games-url", "", "games API the Discord bot calls (e.g. http://127.0.0.1:8081 in local dev); empty = this server")
	flag.StringVar(&cfg.toolsURL, "tools-url", "", "server the chat calls for games, discord and fitness (local dev, e.g. http://127.0.0.1:8081); empty = this server")
	flag.Parse()

	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	if err := run(cfg, log); err != nil {
		log.Error("server stopped", "err", err)
		os.Exit(1)
	}
}

// run is main with errors as values: it returns instead of exiting, so
// deferred cleanup runs and the logic stays testable.
func run(cfg config, log *slog.Logger) error {
	// Cancelled on Ctrl-C (SIGINT) or `docker stop` (SIGTERM).
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Shared profiles first: tools check their data against them.
	us, err := users.Open(filepath.Join(cfg.dataDir, "users"))
	if err != nil {
		return fmt.Errorf("open users store: %w", err)
	}
	store, err := fitness.Open(filepath.Join(cfg.dataDir, "fitness"), us)
	if err != nil {
		return fmt.Errorf("open fitness store: %w", err)
	}
	gameServers, err := games.Open(filepath.Join(cfg.dataDir, "games"))
	if err != nil {
		return fmt.Errorf("open games store: %w", err)
	}
	var docker *games.Docker
	if cfg.docker != "" {
		docker = games.NewDocker(cfg.docker)
	}
	// Creating game servers as ZimaOS apps (decision #66): off unless a
	// ZimaOS account is set. The password stays in the environment only.
	var zima *games.ZimaOS
	if user := os.Getenv("ZIMAOS_USERNAME"); user != "" {
		// Default: the server's LAN address when GAMES_ADDRESS is set (works
		// without extra_hosts), else host.docker.internal.
		base := "http://host.docker.internal"
		if addr := os.Getenv("GAMES_ADDRESS"); addr != "" {
			base = "http://" + addr
		}
		password, from, err := zimaPassword(filepath.Join(cfg.dataDir, "games", "zimaos-password.txt"))
		if err != nil {
			return err
		}
		// Never the password itself: its length and how many $ it has are
		// enough to see whether Compose or the form changed it.
		log.Info("zimaos sign-in", "user", user, "password_from", from,
			"password_length", len([]rune(password)), "password_dollars", strings.Count(password, "$"))
		zima = games.NewZimaOS(envOr("ZIMAOS_URL", base), user, password)
	}
	deployer := games.NewDeployer(zima, envOr("GAMES_STORAGE", "/DATA/AppData"), games.NewAudit(filepath.Join(cfg.dataDir, "games"), log))
	deployer.Address = os.Getenv("GAMES_ADDRESS")
	deployer.TZ = os.Getenv("TZ")
	if cfg.domain != "" {
		deployer.PublicURL = "https://games." + cfg.domain
	}
	discordStore, err := discord.Open(filepath.Join(cfg.dataDir, "discord"))
	if err != nil {
		return fmt.Errorf("open discord store: %w", err)
	}
	gamesURL := cfg.games
	if gamesURL == "" {
		gamesURL = localURL(cfg.addr)
	}
	bot := discord.NewBot(os.Getenv("DISCORD_TOKEN"), discordStore, discord.NewGamesHTTP(gamesURL), log)
	log.Info("stores loaded", "users", len(us.Users()), "exercises", len(store.Exercises()), "plans", len(store.Plans()))

	// Each tool gets its own mux on its own subdomain (#5, ADR 0003).
	tools := hostroute.New(cfg.tool, cfg.domain)
	mounted := func() []string { return tools.Names() }
	tools.Handle("fitness", toolMux(us, mounted, fitnessweb.Dist, log, func(mux *http.ServeMux) {
		fitness.Register(mux, store, log)
	}))
	tools.Handle("games", toolMux(us, mounted, gamesweb.Dist, log, func(mux *http.ServeMux) {
		games.Register(mux, gameServers, docker, deployer, log)
	}))
	tools.Handle("discord", toolMux(us, mounted, discordweb.Dist, log, func(mux *http.ServeMux) {
		discord.Register(mux, discordStore, bot, log)
	}))
	// The chat (#74) is optional: no Ollama, no chat, and every other
	// tool hides its shortcut (GET /api/tools).
	if ollama := os.Getenv("OLLAMA_URL"); ollama != "" {
		model := chat.NewOllama(ollama, envOr("OLLAMA_MODEL", chat.DefaultModel))
		toolsURL := cmp.Or(cfg.toolsURL, localURL(cfg.addr))
		c := chat.New(model, chat.NewInternal(toolsURL), log)
		tools.Handle("chat", toolMux(us, mounted, chatweb.Dist, log, func(mux *http.ServeMux) {
			chat.Register(mux, c, us, log)
		}))
		log.Info("chat on", "ollama", ollama, "model", model.Name())
	}
	// The tools home page (#46): shortcuts only, no API of its own.
	tools.Handle("tools", toolMux(us, mounted, toolsweb.Dist, log, func(*http.ServeMux) {}))
	if cfg.tool != "" && !slices.Contains(tools.Names(), cfg.tool) {
		return fmt.Errorf("-tool %q: no such tool (have %v)", cfg.tool, tools.Names())
	}
	log.Info("tools mounted", "version", version, "tools", tools.Names(), "only", cfg.tool, "domain", cfg.domain, "docker", cfg.docker != "", "zimaos", zima != nil)
	if cfg.domain == "" && cfg.tool == "" {
		log.Warn("no DOMAIN set: any <tool>.<anything> host is served, which DNS rebinding can abuse; set DOMAIN in production")
	}

	// Health checks answer on any host, including a bare IP.
	root := http.NewServeMux()
	root.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("ok " + version + "\n"))
	})
	root.Handle("/", tools)

	srv := &http.Server{
		Addr:    cfg.addr,
		Handler: httpx.Secure(root), // CSRF + security headers, decision #48
		// Slow-client limits. No WriteTimeout: it would cut off long-lived
		// responses like the games tool's live log stream.
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}

	// ListenAndServe blocks, so it runs in a goroutine while this one
	// waits for either a server failure or a shutdown signal.
	errc := make(chan error, 1)
	go func() {
		log.Info("listening", "addr", cfg.addr)
		errc <- srv.ListenAndServe()
	}()

	// The bot runs until ctx ends (Ctrl-C, docker stop), then disconnects.
	botDone := make(chan struct{})
	go func() {
		defer close(botDone)
		bot.Run(ctx)
	}()
	// stop() cancels ctx, so this never waits on a bot that's still running
	// (e.g. when the server fails to start).
	defer func() { stop(); <-botDone }()

	select {
	case err := <-errc:
		return err // failed to start, e.g. port already in use
	case <-ctx.Done():
	}

	// Graceful shutdown: stop accepting, let in-flight requests finish.
	// Store writes happen inside requests, so no write is cut off midway.
	log.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}
	if err := <-errc; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// localURL is this server's own address, for calls to itself:
// ":8080" → "http://127.0.0.1:8080".
func localURL(addr string) string {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return "http://" + addr
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	return "http://" + net.JoinHostPort(host, port)
}

// toolMux builds one tool's mux: the shared profiles API (every tool shows
// the same picker, ADR 0007), the tool's own API via register, and its UI
// when built in (-tags webembed; dist is nil otherwise). Unknown API paths
// stay a JSON 404 instead of falling through to index.html.
func toolMux(us *users.Store, mounted func() []string, dist fs.FS, log *slog.Logger, register func(*http.ServeMux)) *http.ServeMux {
	mux := http.NewServeMux()
	users.Register(mux, us, log)
	// Which tools this server runs, so shortcuts to optional ones (the
	// chat) only show when they're there.
	mux.HandleFunc("GET /api/tools", func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteJSON(w, http.StatusOK, mounted())
	})
	register(mux)
	if dist != nil {
		mux.HandleFunc("GET /api/", func(w http.ResponseWriter, r *http.Request) {
			httpx.WriteError(w, http.StatusNotFound, "not found")
		})
		mux.Handle("GET /", httpx.SPA(dist))
	}
	return mux
}

// envOr returns the environment variable key, or fallback when it's unset.
func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// zimaPassword returns the ZimaOS password and where it came from: the
// file at path when it exists (one line, no Compose escaping to get
// wrong), else ZIMAOS_PASSWORD.
func zimaPassword(path string) (password, from string, err error) {
	b, err := os.ReadFile(path)
	switch {
	case err == nil:
		return strings.TrimRight(string(b), "\r\n"), path, nil
	case !errors.Is(err, fs.ErrNotExist):
		return "", "", fmt.Errorf("read ZimaOS password: %w", err)
	}
	return os.Getenv("ZIMAOS_PASSWORD"), "ZIMAOS_PASSWORD", nil
}
