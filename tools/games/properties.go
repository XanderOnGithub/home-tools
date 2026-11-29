package games

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/XanderOnGithub/home-tools/internal/httpx"
)

// The server.properties editor (decision #70): known settings as fields
// with labels and the right input, every other key as text. Changing a
// value rewrites only that line (comments, order and everything else
// stay byte for byte), after a backup; it applies on the next restart.
// Keys Home Tools itself depends on (RCON, ports) can't be changed here,
// so the page can never cut Home Tools off from the server.

type propField struct {
	Key     string   `json:"key"`
	Label   string   `json:"label"`
	Help    string   `json:"help,omitempty"`
	Kind    string   `json:"kind"` // text | bool | int | select
	Options []string `json:"options,omitempty"`
	Min     int      `json:"min,omitempty"`
	Max     int      `json:"max,omitempty"`
	Group   string   `json:"group"` // Players | Gameplay | World | Advanced
}

var propFields = []propField{
	{Key: "motd", Label: "Message in the server list", Kind: "text", Group: "Players"},
	{Key: "max-players", Label: "Player slots", Kind: "int", Min: 1, Max: 1000, Group: "Players"},
	{Key: "white-list", Label: "Whitelist", Help: "Only people on the whitelist can join.", Kind: "bool", Group: "Players"},
	{Key: "enforce-whitelist", Label: "Kick people taken off the whitelist", Kind: "bool", Group: "Players"},
	{Key: "online-mode", Label: "Check Minecraft accounts", Help: "Off lets anyone join with any name. Leave on unless you know why.", Kind: "bool", Group: "Players"},
	{Key: "player-idle-timeout", Label: "Kick idle players after (minutes, 0 = never)", Kind: "int", Min: 0, Max: 1440, Group: "Players"},
	{Key: "gamemode", Label: "Game mode", Kind: "select", Options: []string{"survival", "creative", "adventure", "spectator"}, Group: "Gameplay"},
	{Key: "force-gamemode", Label: "Put everyone in this mode when they join", Kind: "bool", Group: "Gameplay"},
	{Key: "difficulty", Label: "Difficulty", Kind: "select", Options: []string{"peaceful", "easy", "normal", "hard"}, Group: "Gameplay"},
	{Key: "hardcore", Label: "Hardcore", Help: "One life: dying makes you a spectator.", Kind: "bool", Group: "Gameplay"},
	{Key: "pvp", Label: "Players can hurt each other", Kind: "bool", Group: "Gameplay"},
	{Key: "allow-flight", Label: "Allow flying (mods, elytra lag)", Help: "On stops kicks for “flying” on laggy servers and with some plugins.", Kind: "bool", Group: "Gameplay"},
	{Key: "spawn-protection", Label: "Spawn protection (blocks around spawn only operators can change)", Kind: "int", Min: 0, Max: 64, Group: "Gameplay"},
	{Key: "allow-nether", Label: "Nether", Kind: "bool", Group: "World"},
	{Key: "generate-structures", Label: "Villages and other structures (new chunks)", Kind: "bool", Group: "World"},
	{Key: "spawn-monsters", Label: "Monsters", Kind: "bool", Group: "World"},
	{Key: "view-distance", Label: "View distance (chunks)", Help: "Lower is lighter on the server.", Kind: "int", Min: 3, Max: 32, Group: "World"},
	{Key: "simulation-distance", Label: "Simulation distance (chunks)", Kind: "int", Min: 3, Max: 32, Group: "World"},
	{Key: "level-seed", Label: "Seed", Help: "Only used when a new world is made.", Kind: "text", Group: "World"},
	{Key: "require-resource-pack", Label: "Players must accept the resource pack", Kind: "bool", Group: "Advanced"},
	{Key: "resource-pack-prompt", Label: "Resource pack message", Kind: "text", Group: "Advanced"},
	{Key: "enable-command-block", Label: "Command blocks", Kind: "bool", Group: "Advanced"},
	{Key: "sync-chunk-writes", Label: "Safer world saving (slower)", Kind: "bool", Group: "Advanced"},
}

// lockedProps are never changed here: Home Tools reaches the server
// through them, or changing them means another world folder or address.
var lockedProps = []string{
	"enable-rcon", "rcon.port", "rcon.password", "server-port", "server-ip",
	"enable-query", "query.port", "level-name", "broadcast-rcon-to-ops",
	"resource-pack", "resource-pack-sha1", "resource-pack-id", // set from the Resource pack picker
}

// secretProps are never sent to browsers.
var secretProps = []string{"rcon.password", "management-server-secret"}

type propValue struct {
	propField
	Value  string `json:"value"`
	Locked bool   `json:"locked,omitempty"`
}

type propsView struct {
	Fields   []propValue `json:"fields"` // known settings in the file, in propFields order
	Other    []propValue `json:"other"`  // every other key, as text, in file order
	Writable bool        `json:"writable"`
	Hint     string      `json:"writable_hint,omitempty"`
}

// getProperties answers the editor's fields.
func (h *handlers) getProperties(w http.ResponseWriter, r *http.Request) {
	_, dir, ok := h.mcServer(w, r)
	if !ok {
		return
	}
	lines, err := readPropertyLines(dir)
	if err != nil {
		httpx.WriteError(w, http.StatusConflict, "couldn't read server.properties: "+err.Error())
		return
	}
	v := propsView{Fields: []propValue{}, Other: []propValue{}}
	v.Writable, v.Hint = writable(dir)
	have := map[string]string{}
	var order []string
	for _, l := range lines {
		if l.key != "" {
			have[l.key] = l.value
			order = append(order, l.key)
		}
	}
	for _, f := range propFields {
		if val, ok := have[f.Key]; ok {
			v.Fields = append(v.Fields, propValue{propField: f, Value: val, Locked: slices.Contains(lockedProps, f.Key)})
		}
	}
	for _, k := range order {
		if slices.ContainsFunc(propFields, func(f propField) bool { return f.Key == k }) {
			continue
		}
		val := have[k]
		if slices.Contains(secretProps, k) {
			val = ""
		}
		v.Other = append(v.Other, propValue{propField: propField{Key: k, Label: k, Kind: "text", Group: "Other"}, Value: val, Locked: slices.Contains(lockedProps, k) || slices.Contains(secretProps, k)})
	}
	httpx.WriteJSON(w, http.StatusOK, v)
}

// putProperties changes some values: {"values": {"motd": "Hi", "pvp": "false"}}.
func (h *handlers) putProperties(w http.ResponseWriter, r *http.Request) {
	srv, dir, ok := h.mcServer(w, r)
	if !ok {
		return
	}
	var body struct {
		Values map[string]string `json:"values"`
	}
	if err := httpx.DecodeJSON(w, r, &body); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if len(body.Values) == 0 || len(body.Values) > 100 {
		httpx.WriteError(w, http.StatusBadRequest, "nothing to change")
		return
	}
	for k, v := range body.Values {
		if err := checkProperty(k, v); err != nil {
			httpx.WriteError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	h.change(w, r, srv, dir, func(_ context.Context, b *backup, _ platform) ([]string, error) {
		if err := editProperties(b, dir, body.Values); err != nil {
			return nil, err
		}
		keys := make([]string, 0, len(body.Values))
		for k := range body.Values {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		return []string{"Changed " + strings.Join(keys, ", ")}, nil
	})
}

// checkProperty refuses locked keys and values of the wrong shape.
func checkProperty(key, value string) error {
	if slices.Contains(lockedProps, key) || slices.Contains(secretProps, key) {
		return fmt.Errorf("%s can't be changed here (Home Tools needs it as it is)", key)
	}
	if key == "" || len(key) > 100 || strings.IndexFunc(key, func(r rune) bool {
		return !(r == '-' || r == '.' || r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r))
	}) >= 0 {
		return fmt.Errorf("not a setting name: %q", key)
	}
	if utf8.RuneCountInString(value) > 1000 || strings.IndexFunc(value, unicode.IsControl) >= 0 {
		return fmt.Errorf("%s: one line, at most 1000 characters", key)
	}
	i := slices.IndexFunc(propFields, func(f propField) bool { return f.Key == key })
	if i < 0 {
		return nil
	}
	f := propFields[i]
	switch f.Kind {
	case "bool":
		if value != "true" && value != "false" {
			return fmt.Errorf("%s: true or false", f.Label)
		}
	case "int":
		n, err := strconv.Atoi(value)
		if err != nil || n < f.Min || n > f.Max {
			return fmt.Errorf("%s: a whole number from %d to %d", f.Label, f.Min, f.Max)
		}
	case "select":
		if !slices.Contains(f.Options, value) {
			return fmt.Errorf("%s: one of %s", f.Label, strings.Join(f.Options, ", "))
		}
	}
	return nil
}

// propLine is one line of server.properties: a comment/blank (key == "")
// or key=value (value unescaped). raw is the line as written.
type propLine struct {
	raw, key, value string
}

func readPropertyLines(dir string) ([]propLine, error) {
	raw, err := os.ReadFile(filepath.Join(dir, "server.properties"))
	if err != nil {
		return nil, err
	}
	var out []propLine
	for _, line := range strings.SplitAfter(string(raw), "\n") {
		if line == "" {
			continue
		}
		l := propLine{raw: line}
		t := strings.TrimSpace(line)
		if t != "" && t[0] != '#' && t[0] != '!' {
			if k, v, ok := strings.Cut(t, "="); ok {
				l.key, l.value = strings.TrimSpace(k), unescapeProperty(strings.TrimSpace(v))
			}
		}
		out = append(out, l)
	}
	return out, nil
}

// editProperties sets values (adding missing keys at the end), keeping
// every other line exactly as it was, after backing the file up.
func editProperties(b *backup, dir string, values map[string]string) error {
	lines, err := readPropertyLines(dir)
	if err != nil {
		return err
	}
	done := map[string]bool{}
	var out strings.Builder
	for _, l := range lines {
		v, ok := values[l.key]
		if l.key == "" || !ok {
			out.WriteString(l.raw)
			continue
		}
		out.WriteString(l.key + "=" + escapeProperty(v) + "\n")
		done[l.key] = true
	}
	keys := make([]string, 0, len(values))
	for k := range values {
		if !done[k] {
			keys = append(keys, k)
		}
	}
	slices.Sort(keys)
	text := out.String()
	if len(keys) > 0 && text != "" && !strings.HasSuffix(text, "\n") {
		out.WriteString("\n")
	}
	for _, k := range keys {
		out.WriteString(k + "=" + escapeProperty(values[k]) + "\n")
	}
	return b.write(filepath.Join(dir, "server.properties"), []byte(out.String()))
}

// unescapeProperty reads a Java properties value: \: \= \\ \t \n and \uXXXX.
func unescapeProperty(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c != '\\' || i+1 == len(s) {
			b.WriteByte(c)
			continue
		}
		i++
		switch s[i] {
		case 't':
			b.WriteByte('\t')
		case 'n':
			b.WriteByte('\n')
		case 'r':
			b.WriteByte('\r')
		case 'f':
			b.WriteByte('\f')
		case 'u':
			if i+4 < len(s) {
				if n, err := strconv.ParseUint(s[i+1:i+5], 16, 32); err == nil {
					r := rune(n)
					i += 4
					// A pair of \uD8xx\uDCxx is one character outside the BMP.
					if utf16.IsSurrogate(r) && i+6 < len(s) && s[i+1] == '\\' && s[i+2] == 'u' {
						if lo, err := strconv.ParseUint(s[i+3:i+7], 16, 32); err == nil {
							r = utf16.DecodeRune(r, rune(lo))
							i += 6
						}
					}
					b.WriteRune(r)
					continue
				}
			}
			b.WriteByte('u')
		default:
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

// escapeProperty writes a value the way Java's Properties.store does:
// backslash, = and : escaped, anything outside ASCII as \uXXXX.
func escapeProperty(s string) string {
	var b strings.Builder
	for i, r := range s {
		switch {
		case r == '\\' || r == '=' || r == ':' || r == '#' || r == '!':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r == ' ' && i == 0:
			b.WriteString(`\ `)
		case r > 0x7e || r < 0x20:
			for _, u := range utf16Units(r) {
				fmt.Fprintf(&b, `\u%04X`, u)
			}
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func utf16Units(r rune) []uint16 { return utf16.Encode([]rune{r}) }
