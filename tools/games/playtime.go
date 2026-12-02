package games

import (
	"bufio"
	"compress/gzip"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/XanderOnGithub/home-tools/internal/httpx"
)

// Playtime over days, from a Minecraft server's own saved logs
// (logs/latest.log and the gzipped ones Minecraft rolls each day or
// restart, named 2026-11-30-1.log.gz). Unlike the activity of #40 (this
// container run only, in memory), this covers weeks, so "who was on last"
// and "who played most this month" have answers. Read on demand; nothing
// stored. Log lines only carry a time of day, in the container's clock:
// the date comes from the file name (latest.log: its modification day),
// a time that goes backwards means midnight passed, and the offset
// between the container's clock and ours is read off latest.log's last
// line vs when the file was last written.

const (
	maxPlaytimeDays = 90
	maxLogFile      = 64 << 20 // per file, uncompressed; a day's log is far smaller
	maxPlayEvents   = 40
)

// Playtime is GET /api/servers/{id}/playtime's answer.
type Playtime struct {
	Days    int          `json:"days"`
	From    time.Time    `json:"from,omitzero"` // the oldest line read in the window
	Players []PlayerTime `json:"players"`       // most played first
	Events  []Event      `json:"events"`        // joins and leaves, newest first
}

// PlayerTime is one player's total in the window.
type PlayerTime struct {
	Name     string    `json:"name"`
	Seconds  int64     `json:"seconds"`
	Sessions int       `json:"sessions"`
	LastSeen time.Time `json:"last_seen"` // their last leave, or when they joined if still on
	Online   bool      `json:"online,omitempty"`
}

var (
	logClock     = regexp.MustCompile(`^\[(\d\d):(\d\d):(\d\d)`)
	rolledLog    = regexp.MustCompile(`^(\d{4}-\d\d-\d\d)-(\d+)\.log\.gz$`)
	serverStarts = regexp.MustCompile(`\]: Starting minecraft server version`)
	serverStops  = regexp.MustCompile(`\]: Stopping (the )?server\s*$`)
)

func (h *handlers) getPlaytime(w http.ResponseWriter, r *http.Request) {
	_, dir, ok := h.mcServer(w, r)
	if !ok {
		return
	}
	days := 30
	if s := r.URL.Query().Get("days"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 || n > maxPlaytimeDays {
			httpx.WriteError(w, http.StatusBadRequest, "days must be 1 to "+strconv.Itoa(maxPlaytimeDays))
			return
		}
		days = n
	}
	p, err := readPlaytime(filepath.Join(dir, "logs"), time.Now(), days)
	if err != nil {
		httpx.ServerError(w, r, h.log, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, p)
}

// logFile is one log to read, in order.
type logFile struct {
	path string
	day  time.Time // the day its first line is on (midnight, container clock as UTC)
	n    int
	gz   bool
}

// readPlaytime totals who played in the last days, from the logs in dir.
// A missing folder is no playtime.
func readPlaytime(dir string, now time.Time, days int) (Playtime, error) {
	out := Playtime{Days: days, Players: []PlayerTime{}, Events: []Event{}}
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return out, nil
	}
	if err != nil {
		return out, err
	}

	// The container's clock vs ours, from latest.log.
	offset := time.Duration(0)
	var latest *logFile
	if info, err := os.Stat(filepath.Join(dir, "latest.log")); err == nil {
		mod := info.ModTime()
		last, n, err := lastClock(filepath.Join(dir, "latest.log"))
		if err != nil {
			return out, err
		}
		// Guess the container's offset: its clock at the last line vs
		// our UTC clock when the file was written, to the nearest 15 min.
		modUTC := mod.UTC()
		midnight := modUTC.Truncate(24 * time.Hour)
		if last >= 0 {
			diff := last - modUTC.Sub(midnight)
			for diff > 12*time.Hour {
				diff -= 24 * time.Hour
			}
			for diff < -12*time.Hour {
				diff += 24 * time.Hour
			}
			offset = diff.Round(15 * time.Minute)
		}
		localMod := modUTC.Add(offset)
		day := localMod.Truncate(24*time.Hour).AddDate(0, 0, -n) // n midnights inside the file
		latest = &logFile{path: filepath.Join(dir, "latest.log"), day: day}
	}

	cutoff := now.UTC().Add(offset).AddDate(0, 0, -days) // container clock
	var files []logFile
	for _, e := range entries {
		m := rolledLog.FindStringSubmatch(e.Name())
		if m == nil || e.IsDir() {
			continue
		}
		day, err := time.Parse("2006-01-02", m[1])
		if err != nil || day.Before(cutoff.Truncate(24*time.Hour).AddDate(0, 0, -1)) {
			continue
		}
		n, _ := strconv.Atoi(m[2])
		files = append(files, logFile{path: filepath.Join(dir, e.Name()), day: day, n: n, gz: true})
	}
	slices.SortFunc(files, func(a, b logFile) int {
		if c := a.day.Compare(b.day); c != 0 {
			return c
		}
		return a.n - b.n
	})
	if latest != nil {
		files = append(files, *latest)
	}

	t := newTally(cutoff)
	for _, f := range files {
		if err := t.read(f); err != nil {
			return out, err
		}
	}
	nowLocal := now.UTC().Add(offset)
	running := latest != nil && !t.stopped
	t.closeAll(nowLocal, running)

	toUTC := func(at time.Time) time.Time { return at.Add(-offset) } // container clock → real time
	if !t.from.IsZero() {
		out.From = toUTC(t.from)
	}
	for _, p := range t.players {
		p.LastSeen = toUTC(p.LastSeen)
		out.Players = append(out.Players, *p)
	}
	slices.SortFunc(out.Players, func(a, b PlayerTime) int {
		if a.Seconds != b.Seconds {
			return int(b.Seconds - a.Seconds)
		}
		return b.LastSeen.Compare(a.LastSeen)
	})
	for i := len(t.events) - 1; i >= 0 && len(out.Events) < maxPlayEvents; i-- {
		e := t.events[i]
		e.At = toUTC(e.At)
		out.Events = append(out.Events, e)
	}
	return out, nil
}

// lastClock returns the time of day of path's last timestamped line
// (-1 if none) and how many times the clock went backwards (midnights).
func lastClock(path string) (time.Duration, int, error) {
	f, err := os.Open(path)
	if err != nil {
		return -1, 0, err
	}
	defer f.Close()
	last, n := time.Duration(-1), 0
	err = eachLine(io.LimitReader(f, maxLogFile), func(line string) {
		if c, ok := clockOf(line); ok {
			if last >= 0 && c < last-time.Hour { // allow small jitter
				n++
			}
			last = c
		}
	})
	return last, n, err
}

func clockOf(line string) (time.Duration, bool) {
	m := logClock.FindStringSubmatch(line)
	if m == nil {
		return 0, false
	}
	h, _ := strconv.Atoi(m[1])
	mi, _ := strconv.Atoi(m[2])
	s, _ := strconv.Atoi(m[3])
	return time.Duration(h)*time.Hour + time.Duration(mi)*time.Minute + time.Duration(s)*time.Second, true
}

func eachLine(r io.Reader, fn func(string)) error {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	for sc.Scan() {
		fn(sc.Text())
	}
	if err := sc.Err(); err != nil && err != bufio.ErrTooLong {
		return err
	}
	return nil
}

// tally adds up sessions across the files, in the container's clock.
type tally struct {
	cutoff  time.Time
	from    time.Time
	last    time.Time // the newest line seen
	stopped bool      // the newest run logged its stop
	online  map[string]time.Time
	players map[string]*PlayerTime
	events  []Event
}

func newTally(cutoff time.Time) *tally {
	return &tally{cutoff: cutoff, online: map[string]time.Time{}, players: map[string]*PlayerTime{}}
}

func (t *tally) read(f logFile) error {
	file, err := os.Open(f.path)
	if err != nil {
		return err
	}
	defer file.Close()
	var r io.Reader = file
	if f.gz {
		z, err := gzip.NewReader(file)
		if err != nil {
			return nil // a half-written or odd file: skip it
		}
		defer z.Close()
		r = z
	}
	day, prev := f.day, time.Duration(-1)
	return eachLine(io.LimitReader(r, maxLogFile), func(line string) {
		c, ok := clockOf(line)
		if !ok {
			return
		}
		if prev >= 0 && c < prev-time.Hour {
			day = day.AddDate(0, 0, 1)
		}
		prev = c
		at := day.Add(c)
		if at.Before(t.last) { // overlapping files: never go back in time
			at = t.last
		}
		t.last = at
		switch {
		case serverStarts.MatchString(line):
			t.closeAll(at, false) // a crash leaves people "online"; the restart ends that
			t.stopped = false
		case serverStops.MatchString(line):
			t.closeAll(at, false)
			t.stopped = true
		default:
			if m := mcJoinLeave.FindStringSubmatch(line); m != nil {
				if m[2] == "joined" {
					t.join(at, m[1])
				} else {
					t.leave(at, m[1])
				}
			}
		}
	})
}

func (t *tally) join(at time.Time, name string) {
	if _, ok := t.online[name]; ok {
		return
	}
	t.online[name] = at
	if !at.Before(t.cutoff) {
		t.note(at)
		t.events = append(t.events, Event{At: at, Player: name, Kind: "join"})
	}
}

func (t *tally) leave(at time.Time, name string) {
	start, ok := t.online[name]
	if !ok {
		return
	}
	delete(t.online, name)
	t.count(name, start, at, false)
	if !at.Before(t.cutoff) {
		t.events = append(t.events, Event{At: at, Player: name, Kind: "leave"})
	}
}

// closeAll ends every open session at at; still = they're on right now.
func (t *tally) closeAll(at time.Time, still bool) {
	for name, start := range t.online {
		t.count(name, start, at, still)
	}
	clear(t.online)
}

// count adds the part of one session inside the window.
func (t *tally) count(name string, start, end time.Time, still bool) {
	if end.Before(t.cutoff) {
		return
	}
	if start.Before(t.cutoff) {
		start = t.cutoff
	}
	t.note(start)
	p := t.players[name]
	if p == nil {
		p = &PlayerTime{Name: strings.TrimSpace(name)}
		t.players[name] = p
	}
	p.Seconds += int64(end.Sub(start) / time.Second)
	p.Sessions++
	if still {
		p.Online, p.LastSeen = true, start
	} else if end.After(p.LastSeen) && !p.Online {
		p.LastSeen = end
	}
}

func (t *tally) note(at time.Time) {
	if t.from.IsZero() || at.Before(t.from) {
		t.from = at
	}
}
