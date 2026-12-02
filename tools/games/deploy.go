package games

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/XanderOnGithub/home-tools/internal/jsonfile"
)

// hostGateway is the server itself as the Home Tools container sees it
// (extra_hosts: host.docker.internal:host-gateway in its compose file).
// New servers publish their ports on the server, so Home Tools reaches
// RCON and Steam queries there.
const hostGateway = "host.docker.internal"

// Deployer creates and removes game servers as ZimaOS apps (decision #66).
// Browsers send a game and its settings, never a compose file: the
// container is always built from the game's adapter, its folders always
// sit under the storage root, and nothing else is mounted.
type Deployer struct {
	zima    *ZimaOS // nil: not configured, so creating is off (Reason says why)
	storage string  // root folder for new servers' data, e.g. /DATA/AppData
	// Address is what players type to reach the server (its LAN name or
	// IP), shown with each managed server's port. "" = not shown.
	Address string
	TZ      string // passed to new servers so their logs use local time
	// PublicURL is the games tool as browsers reach it
	// ("https://games.<DOMAIN>"), for the owner's ZimaOS app icons; "" =
	// the repo's icons.
	PublicURL string

	store  *Store
	docker *Docker
	audit  *Audit
	log    *slog.Logger

	mu   sync.Mutex
	jobs map[string]*Job
}

// NewDeployer returns a deployer; zima may be nil (creating is then off).
func NewDeployer(zima *ZimaOS, storage string, audit *Audit) *Deployer {
	return &Deployer{zima: zima, storage: path.Clean(storage), audit: audit, jobs: map[string]*Job{}}
}

// Reason says why creating servers is off, or "" when it's on.
func (d *Deployer) Reason() string {
	switch {
	case d == nil || d.zima == nil:
		return "ZimaOS isn't connected: set ZIMAOS_USERNAME and ZIMAOS_PASSWORD in the Home Tools app (deploy/README.md)."
	case d.docker == nil:
		return "Docker isn't connected, so new servers can't be watched while they start."
	}
	return ""
}

// Request is what the wizard sends: a game and its settings.
type Request struct {
	Game   Game              `json:"game"`
	Values map[string]string `json:"values"`
}

// plan is a checked request: everything needed to install it.
type plan struct {
	adapter Adapter
	values  Values
	build   Build
	server  Server // to register; Managed set
	compose []byte
}

// Review is what the review step shows.
type Review struct {
	ServerID string `json:"server_id"`
	Rows     []Row  `json:"rows"`
}

// prepare checks req and builds its plan: values against the fields, the
// game's own rules, and conflicts with servers Home Tools knows and apps
// ZimaOS has. It doesn't ask ZimaOS to check the compose file (check does).
func (d *Deployer) prepare(ctx context.Context, req Request) (plan, error) {
	a := adapterFor(req.Game)
	if a == nil {
		return plan{}, fmt.Errorf("%w: Home Tools can't create %q servers", ErrInvalid, req.Game)
	}
	fields := allFields(a)
	values, err := checkValues(fields, req.Values)
	if err != nil {
		return plan{}, err
	}
	b, err := a.Build(values)
	if err != nil {
		return plan{}, err
	}
	apps, err := d.zima.Apps(ctx)
	if err != nil {
		return plan{}, d.zimaErr("couldn't list ZimaOS's apps", err)
	}
	taken := map[string]bool{}
	for _, app := range apps {
		taken[strings.ToLower(app.ID)] = true
		for _, s := range app.Services {
			taken[strings.ToLower(s.Container)] = true
		}
	}
	for _, s := range d.store.Servers() {
		taken[strings.ToLower(s.ID)] = true
		taken[strings.ToLower(s.Container)] = true
	}
	for _, b := range d.store.Broken() { // never write over a file being fixed
		taken[strings.ToLower(strings.TrimSuffix(b.File, ".json"))] = true
	}
	id := freeID(slug(values.Str(keyName), string(req.Game)), taken)

	// Ports: none twice in this server, none used by another server Home
	// Tools created. ZimaOS checks its own apps' ports at install.
	used := map[string]string{} // "25565/tcp" → server name
	for _, s := range d.store.Servers() {
		if s.Managed == nil || s.Archived {
			continue
		}
		for _, p := range s.Managed.Ports {
			used[portKey(p)] = s.Name
		}
	}
	for i, p := range b.Ports {
		if other, ok := used[portKey(p)]; ok {
			return plan{}, fmt.Errorf("%w: port %d (%s) is already used by %s; pick another under Advanced", ErrInvalid, p.Number, p.Protocol, other)
		}
		if slices.ContainsFunc(b.Ports[:i], func(q Port) bool { return portKey(q) == portKey(p) }) {
			return plan{}, fmt.Errorf("%w: port %d is used twice", ErrInvalid, p.Number)
		}
	}

	storage := path.Join(d.storage, id)
	srv := b.Server
	srv.Query = d.queryAddress(srv.Query)
	srv.ID, srv.Name, srv.Game, srv.Container = id, values.Str(keyName), req.Game, id
	settings := maps.Clone(values)
	for _, f := range fields {
		if f.Kind == FieldPassword {
			delete(settings, f.Key) // ZimaOS keeps it in the app; Home Tools doesn't need it
		}
	}
	srv.Managed = &Managed{App: id, Storage: storage, Image: b.Image, Ports: b.Ports, Settings: settings}
	compose, err := d.compose(a.Info(), srv, values, b)
	if err != nil {
		return plan{}, err
	}
	return plan{adapter: a, values: values, build: b, server: srv, compose: compose}, nil
}

// check prepares req and lets ZimaOS validate it (a dry run), for the
// review step.
func (d *Deployer) check(ctx context.Context, req Request) (Review, error) {
	p, err := d.prepare(ctx, req)
	if err != nil {
		return Review{}, err
	}
	if err := d.zima.Install(ctx, p.compose, true); err != nil {
		return Review{}, d.zimaErr("ZimaOS won't accept this server", err)
	}
	return p.review(), nil
}

func (p plan) review() Review {
	info := p.adapter.Info()
	rows := []Row{{Label: "Game", Value: info.Name}, {Label: "Name", Value: p.server.Name}}
	rows = append(rows, p.build.Summary...)
	var ports []string
	for _, port := range p.build.Ports {
		ports = append(ports, fmt.Sprintf("%s %d/%s", port.Label, port.Number, port.Protocol))
	}
	cpus := "No limit"
	if n := p.values.Int(keyCPUs); n > 0 {
		cpus = strconv.Itoa(n)
	}
	rows = append(rows,
		Row{Label: "Memory", Value: p.values.Str(keyMemory) + " MB"},
		Row{Label: "CPU cores", Value: cpus},
		Row{Label: "Ports", Value: strings.Join(ports, " · ")},
		Row{Label: "Files", Value: p.server.Managed.Storage},
		Row{Label: "Image", Value: p.build.Image},
	)
	return Review{ServerID: p.server.ID, Rows: rows}
}

// compose writes the ZimaOS app: one service, its ports and folders, and
// the x-casaos block that makes it a dashboard app. It's JSON, which is
// also valid YAML (YAML 1.2 is a superset), so no YAML library is needed.
func (d *Deployer) compose(info GameInfo, srv Server, v Values, b Build) ([]byte, error) {
	env := maps.Clone(b.Env)
	if d.TZ != "" {
		env["TZ"] = d.TZ
	}
	ports := make([]string, len(b.Ports))
	for i, p := range b.Ports {
		ports[i] = fmt.Sprintf("%d:%d/%s", p.Number, p.Number, p.Protocol)
	}
	volumes := make([]map[string]string, len(b.Volumes))
	for i, vol := range b.Volumes {
		volumes[i] = map[string]string{"type": "bind", "source": path.Join(srv.Managed.Storage, vol.Sub), "target": vol.Target}
	}
	limits := map[string]string{"memory": v.Str(keyMemory) + "M"}
	if n := v.Int(keyCPUs); n > 0 {
		limits["cpus"] = strconv.Itoa(n)
	}
	service := map[string]any{
		"image":          b.Image,
		"container_name": srv.Container,
		"restart":        "unless-stopped",
		// Docker waits this long for the game to save its world on stop.
		"stop_grace_period": fmt.Sprintf("%ds", stopTimeoutSec),
		"environment":       env,
		"ports":             ports,
		"volumes":           volumes,
		"deploy":            map[string]any{"resources": map[string]any{"limits": limits}},
		"labels":            map[string]string{"home-tools.server": srv.ID, "home-tools.game": string(srv.Game)},
	}
	if len(b.Command) > 0 {
		service["command"] = b.Command
	}
	if b.Console {
		service["stdin_open"], service["tty"] = true, true
	}
	main := map[string]any{
		"name":     srv.ID,
		"services": map[string]any{srv.ID: service},
		"x-casaos": map[string]any{
			"main":        srv.ID,
			"title":       map[string]string{"custom": srv.Name, "en_us": srv.Name},
			"tagline":     map[string]string{"en_us": info.Name + " server, made in Home Tools"},
			"description": map[string]string{"en_us": info.Tagline + " Manage it in Home Tools (games)."},
			"category":    "Games",
			"author":      "Home Tools",
			"developer":   "Home Tools",
			"icon":        d.appIcon(srv.Game),
			"port_map":    "",
			"index":       "/",
			"scheme":      "http",
		},
	}
	return json.MarshalIndent(main, "", "  ")
}

// appIcon is the ZimaOS app's icon: the owner's art/<game>-app.* served
// by the games tool when there is one and PublicURL says where that is
// (ZimaOS's dashboard loads it in the browser), else the repo's drawing.
func (d *Deployer) appIcon(g Game) string {
	if d.PublicURL != "" && d.store != nil {
		if p, _ := d.store.GameArtPath(g, ArtApp); p != "" {
			return d.PublicURL + "/api/games/" + string(g) + "/art/app"
		}
	}
	return "https://raw.githubusercontent.com/XanderOnGithub/home-tools/main/deploy/icons/zimaos-" + string(g) + ".png"
}

// prepareFolders creates b's volume folders owned by b.Owner, for images
// that don't run as root. Nothing to do for the others: Docker creates
// missing bind folders itself, as root, which is what they run as.
func prepareFolders(storage string, b Build) error {
	if b.Owner == nil {
		return nil
	}
	for _, vol := range b.Volumes {
		dir := path.Join(storage, vol.Sub)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		if err := os.Chown(dir, b.Owner.UID, b.Owner.GID); err != nil {
			return err
		}
	}
	return nil
}

// slug turns a server name into an ID: "Summer Craft!" → "summer-craft".
func slug(name, fallback string) string {
	var b strings.Builder
	dash := false
	for _, c := range strings.ToLower(name) {
		if c >= 'a' && c <= 'z' || c >= '0' && c <= '9' {
			b.WriteRune(c)
			dash = false
		} else if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
	}
	s := strings.TrimRight(b.String(), "-")
	if len(s) > 32 {
		s = strings.TrimRight(s[:32], "-")
	}
	if s == "" {
		s = fallback
	}
	return s
}

// freeID returns id, or id-2, id-3… if it's taken (keys lower case).
func freeID(id string, taken map[string]bool) string {
	for n := 1; ; n++ {
		c := id
		if n > 1 {
			c = id + "-" + strconv.Itoa(n)
		}
		if !taken[c] {
			return c
		}
	}
}

func portKey(p Port) string { return strconv.Itoa(p.Number) + "/" + p.Protocol }

// zimaErr words a ZimaOS failure for people, keeping ZimaOS's own message
// when it refused something (that's the actionable part).
func (d *Deployer) zimaErr(what string, err error) error {
	var ze *ZimaError
	switch {
	case errors.Is(err, ErrZimaOSAuth):
		return fmt.Errorf("%s: %w", what, err)
	case errors.As(err, &ze) && ze.Status < 500:
		return fmt.Errorf("%w: %s: %s", ErrInvalid, what, ze.Message)
	case errors.As(err, &ze):
		return fmt.Errorf("%s: ZimaOS had a problem: %s", what, ze.Message)
	}
	d.log.Error("zimaos", "what", what, "err", err)
	base := d.zima.base
	var dnsErr *net.DNSError
	switch {
	case errors.As(err, &dnsErr):
		return fmt.Errorf("%s: can't find %s. Set ZIMAOS_URL to the address you open the ZimaOS dashboard at (e.g. http://192.168.1.5)", what, dnsErr.Name)
	case errors.Is(err, syscall.ECONNREFUSED):
		return fmt.Errorf("%s: nothing answers at %s. Check the address and port in ZIMAOS_URL", what, base)
	case errors.Is(err, context.DeadlineExceeded) || isTimeout(err):
		return fmt.Errorf("%s: %s didn't answer in time. Check ZIMAOS_URL, or whether a firewall blocks containers from reaching the server", what, base)
	}
	return fmt.Errorf("%s: couldn't reach ZimaOS at %s (%v)", what, base, errors.Unwrap(err))
}

// isTimeout reports whether err is a network timeout.
func isTimeout(err error) bool {
	var ne net.Error
	return errors.As(err, &ne) && ne.Timeout()
}

// queryAddress swaps hostGateway in an adapter's query address for the
// server's LAN address when one is set, so reaching RCON and Steam
// queries doesn't depend on host.docker.internal being configured.
func (d *Deployer) queryAddress(query string) string {
	host, port, err := net.SplitHostPort(query)
	if err != nil || host != hostGateway || d.Address == "" {
		return query
	}
	return net.JoinHostPort(d.Address, port)
}

// Job is one deployment's progress, polled by the wizard's last step.
type Job struct {
	ID       string    `json:"id"`
	ServerID string    `json:"server_id"`
	Name     string    `json:"name"`
	Steps    []Step    `json:"steps"`
	Done     bool      `json:"done"`
	Error    string    `json:"error,omitempty"` // set when it failed; worded for people
	Started  time.Time `json:"started"`
	finished time.Time
}

// Step is one line of the progress list.
type Step struct {
	Label  string    `json:"label"`
	State  StepState `json:"state"`
	Detail string    `json:"detail,omitempty"`
}

type StepState string

const (
	StepPending StepState = "pending"
	StepRunning StepState = "running"
	StepDone    StepState = "done"
	StepFailed  StepState = "failed"
	StepWarning StepState = "warning" // done, but not as hoped (still starting)
)

// The steps, in order (spec §4 step 3). Checking happens before the job.
var stepLabels = []string{
	"Check the settings",
	"Create the ZimaOS app",
	"Add it to Home Tools",
	"Download and start the server",
	"Wait until players can join",
}

// start checks req, then installs it in the background; the job reports
// progress. Errors from checking come back at once (400s).
func (d *Deployer) start(ctx context.Context, req Request) (*Job, error) {
	p, err := d.prepare(ctx, req)
	if err != nil {
		return nil, err
	}
	job := &Job{ID: rand.Text()[:12], ServerID: p.server.ID, Name: p.server.Name, Started: time.Now()}
	for _, l := range stepLabels {
		job.Steps = append(job.Steps, Step{Label: l, State: StepPending})
	}
	job.Steps[0].State = StepDone
	d.mu.Lock()
	for id, j := range d.jobs { // forget finished jobs after an hour
		if j.Done && time.Since(j.finished) > time.Hour {
			delete(d.jobs, id)
		}
	}
	d.jobs[job.ID] = job
	d.mu.Unlock()
	go d.run(job, p)
	return d.Job(job.ID), nil
}

// Job returns a copy of the job with id, or nil.
func (d *Deployer) Job(id string) *Job {
	d.mu.Lock()
	defer d.mu.Unlock()
	j, ok := d.jobs[id]
	if !ok {
		return nil
	}
	c := *j
	c.Steps = slices.Clone(j.Steps)
	return &c
}

// set updates step i of job (and the job when the step failed).
func (d *Deployer) set(job *Job, i int, st StepState, detail string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	job.Steps[i].State, job.Steps[i].Detail = st, detail
	if st == StepFailed {
		job.Error, job.Done, job.finished = detail, true, time.Now()
	}
	if i == len(job.Steps)-1 && (st == StepDone || st == StepWarning) {
		job.Done, job.finished = true, time.Now()
	}
}

// run installs p and watches it start. It doesn't use a request's context:
// the wizard may be closed meanwhile, the server still gets made.
func (d *Deployer) run(job *Job, p plan) {
	ctx := context.Background()
	srv := p.server

	d.set(job, 1, StepRunning, "")
	if err := prepareFolders(srv.Managed.Storage, p.build); err != nil {
		d.log.Error("prepare folders", "server", srv.ID, "err", err)
		d.audit.Record("create", srv.ID, false, err.Error())
		d.set(job, 1, StepFailed, "Home Tools couldn't prepare the server's folders ("+err.Error()+"). Is "+d.storage+" mounted into Home Tools?")
		return
	}
	ictx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	err := d.zima.Install(ictx, p.compose, false)
	cancel()
	if err != nil {
		d.audit.Record("create", srv.ID, false, err.Error())
		d.set(job, 1, StepFailed, d.zimaErr("ZimaOS couldn't create the app", err).Error())
		return
	}
	d.set(job, 1, StepDone, "App "+srv.Managed.App)

	// Registered as soon as ZimaOS has it, so it's never an app Home Tools
	// lost track of (even if Home Tools restarts while it downloads).
	d.set(job, 2, StepRunning, "")
	srv.Managed.CreatedAt = time.Now().UTC()
	if err := d.store.SaveServer(srv); err != nil {
		d.log.Error("register server", "server", srv.ID, "err", err)
		d.audit.Record("create", srv.ID, false, "saving the server file: "+err.Error())
		d.set(job, 2, StepFailed, "Home Tools couldn't save the server ("+err.Error()+"). The ZimaOS app exists; remove it there and try again.")
		return
	}
	d.audit.Record("create", srv.ID, true, fmt.Sprintf("%s app %s, image %s, storage %s", srv.Game, srv.Managed.App, srv.Managed.Image, srv.Managed.Storage))
	d.set(job, 2, StepDone, "")

	// ZimaOS pulls the image (can take minutes), then starts the container.
	d.set(job, 3, StepRunning, "Downloading "+p.build.Image+"…")
	var st State
	deadline := time.Now().Add(15 * time.Minute)
	for {
		ictx, cancel := context.WithTimeout(ctx, inspectTimeout)
		st, err = d.docker.Inspect(ictx, srv.Container)
		cancel()
		if err == nil && st.Running {
			break
		}
		if err == nil && st.Status == "exited" {
			d.set(job, 3, StepFailed, "The server stopped right after starting. Open its page and look at the log.")
			return
		}
		if time.Now().After(deadline) {
			d.set(job, 3, StepFailed, "It didn't start within 15 minutes. Check the app on the ZimaOS dashboard.")
			return
		}
		time.Sleep(3 * time.Second)
	}
	d.set(job, 3, StepDone, "")

	d.set(job, 4, StepRunning, "The first start downloads the game; this can take a few minutes.")
	if d.waitReady(ctx, srv, st, p.build) {
		d.set(job, 4, StepDone, "")
		return
	}
	d.set(job, 4, StepWarning, "Still starting. It keeps going on its own; its page shows the log.")
}

// waitReady reads the log until the game's ready line shows up, for at
// most the adapter's ReadyMinutes. False when it didn't (yet).
func (d *Deployer) waitReady(ctx context.Context, srv Server, st State, b Build) bool {
	ctx, cancel := context.WithTimeout(ctx, time.Duration(b.ReadyMinutes)*time.Minute)
	defer cancel()
	errReady := errors.New("ready")
	since := st.StartedAt.Add(-time.Second)
	for ctx.Err() == nil {
		err := d.docker.LogsSince(ctx, srv.Container, since, func(at time.Time, text string) error {
			since = at
			if strings.Contains(text, b.ReadyLog) {
				return errReady
			}
			return nil
		})
		if errors.Is(err, errReady) {
			return true
		}
		select {
		case <-ctx.Done():
		case <-time.After(5 * time.Second):
		}
	}
	return false
}

// remove uninstalls a server Home Tools created and archives its file
// (nothing is deleted, #16). deleteFiles also deletes its world and
// settings on the server, which can't be undone.
func (d *Deployer) remove(ctx context.Context, srv Server, deleteFiles bool) error {
	if srv.Managed == nil {
		return fmt.Errorf("%w: %s wasn't created in Home Tools; remove it on the ZimaOS dashboard", ErrInvalid, srv.Name)
	}
	if !jsonfile.ValidID(srv.Managed.App) {
		return fmt.Errorf("%w: bad app ID %q", ErrInvalid, srv.Managed.App)
	}
	err := d.zima.Uninstall(ctx, srv.Managed.App, deleteFiles)
	var ze *ZimaError
	if err != nil && !(errors.As(err, &ze) && ze.Status == 404) { // already gone from ZimaOS: just archive
		d.audit.Record("remove", srv.ID, false, err.Error())
		return d.zimaErr("ZimaOS couldn't remove the app", err)
	}
	srv.Archived = true
	if err := d.store.SaveServer(srv); err != nil {
		return err
	}
	detail := "app " + srv.Managed.App + ", files kept in " + srv.Managed.Storage
	if deleteFiles {
		detail = "app " + srv.Managed.App + ", files deleted"
	}
	d.audit.Record("remove", srv.ID, true, detail)
	return nil
}
