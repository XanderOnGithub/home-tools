package games

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Game adapters (decision #66): everything a game needs to be created
// from Home Tools lives in its adapter: what it is, the settings the New
// Server wizard asks for, and the container those settings become. The
// core (deploy.go) does the shared work: checking values against the
// fields, ports, storage, the ZimaOS app, waiting until it's ready. A new
// game = one new adapter file + one line in adapters; nothing else.
//
// What a game can do once it runs (players, console, whitelist) is still
// decided in handlers.go by game; moving that into adapters comes with
// adoption (phase 2), when every server has an adapter to ask.

// Adapter is one game's deploy logic.
type Adapter interface {
	Info() GameInfo
	// Fields are the game's own settings, shown in the wizard in this
	// order. The core adds name, memory and CPU itself (commonFields).
	Fields() []Field
	// Build turns checked values (every field present, in range) into the
	// container to run. It does cross-field checks the fields can't say
	// (Valheim's password must not be in the server name). Errors wrap
	// ErrInvalid and are worded for people.
	Build(v Values) (Build, error)
}

// adapters is every game Home Tools can create, in catalog order.
var adapters = []Adapter{minecraftAdapter{}, valheimAdapter{}, terrariaAdapter{}, zomboidAdapter{}, sevenDaysAdapter{}, enshroudedAdapter{}}

// adapterFor returns g's adapter, or nil when it has none.
func adapterFor(g Game) Adapter {
	for _, a := range adapters {
		if a.Info().ID == g {
			return a
		}
	}
	return nil
}

// GameInfo describes a game for the catalog (wizard step 1).
type GameInfo struct {
	ID       Game     `json:"id"`
	Name     string   `json:"name"`
	Tagline  string   `json:"tagline"`
	Keywords []string `json:"keywords,omitempty"` // extra words the catalog search matches
	Image    string   `json:"image"`              // the container image, shown in review
	// MemoryMB is the default memory limit; MinMemoryMB the least it runs on.
	MemoryMB    int `json:"memory_mb"`
	MinMemoryMB int `json:"min_memory_mb"`
	// Images are image names (without tag) that mean "this game" when
	// found on ZimaOS (discovery).
	Images []string `json:"-"`
}

// FieldKind says which input a field gets.
type FieldKind string

const (
	FieldText     FieldKind = "text"
	FieldNumber   FieldKind = "number"
	FieldToggle   FieldKind = "toggle"
	FieldSelect   FieldKind = "select"
	FieldPassword FieldKind = "password" // never sent back, masked in review
)

// Field is one setting in the wizard. Values travel as strings ("25565",
// "true"); Values has typed getters.
type Field struct {
	Key      string    `json:"key"`
	Label    string    `json:"label"`
	Help     string    `json:"help,omitempty"`
	Kind     FieldKind `json:"kind"`
	Default  string    `json:"default,omitempty"`
	Options  []Option  `json:"options,omitempty"` // select
	Min      int       `json:"min,omitempty"`     // number
	Max      int       `json:"max,omitempty"`     // number; text: max length
	Required bool      `json:"required,omitempty"`
	Advanced bool      `json:"advanced,omitempty"` // under "Advanced" in the wizard
	Unit     string    `json:"unit,omitempty"`     // shown after a number: "MB"
	// Pattern (text) is checked server-side; PatternHelp says it in words.
	Pattern     *regexp.Regexp `json:"-"`
	PatternHelp string         `json:"pattern_help,omitempty"`
	// Port marks a number field as a host port (checked for conflicts).
	Port bool `json:"port,omitempty"`
}

// Option is one choice of a select field.
type Option struct {
	Value string `json:"value"`
	Label string `json:"label"`
	Help  string `json:"help,omitempty"`
}

// Values are a form's checked values by field key.
type Values map[string]string

func (v Values) Str(key string) string { return v[key] }
func (v Values) Bool(key string) bool  { return v[key] == "true" }
func (v Values) Int(key string) int {
	n, _ := strconv.Atoi(v[key]) // checkValues made sure it's a number
	return n
}

// Build is what an adapter makes of the values: one container, plus what
// Home Tools needs to know about it afterwards.
type Build struct {
	Image   string
	Env     map[string]string
	Ports   []Port
	Volumes []Volume
	// Command, when set, replaces the image's arguments (Terraria takes
	// its world and players as flags, not environment variables).
	Command []string
	// Console keeps stdin open with a terminal: servers that read commands
	// from it (Terraria) quit when it's closed.
	Console bool
	// Owner is the user and group the image runs as, when it isn't root
	// and can't fix its folders itself (Enshrouded runs as 10000:10000).
	// The core creates the volume folders with that owner before the
	// first start; Docker would make them root's.
	Owner *Owner
	// ReadyLog is a piece of the log line the game prints once players can
	// join ("Done (" for Minecraft).
	ReadyLog string
	// ReadyMinutes is how long the first start may take (downloads).
	ReadyMinutes int
	// Server holds the game-specific bits of the Server to register
	// (Query, RCONPassword); the core fills ID, name, game, container.
	Server Server
	// Summary is what the review step shows, in order (no secrets).
	Summary []Row
}

// Port is a published port; the host and container numbers are the same.
type Port struct {
	Number   int    `json:"number"`
	Protocol string `json:"protocol"` // "tcp" or "udp"
	Label    string `json:"label"`    // "Game", "RCON (admin)"
}

// Owner is a numeric user and group.
type Owner struct{ UID, GID int }

// Volume is a folder inside the server's storage folder, mounted at Target.
type Volume struct {
	Sub    string // "data" → <storage>/<id>/data
	Target string // "/data"
}

// Row is one line of the review step.
type Row struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// Common settings every game has. The core adds them before the game's
// own fields and handles them itself.
const (
	keyName   = "name"
	keyMemory = "memory_mb"
	keyCPUs   = "cpus"
)

func commonFields(info GameInfo) []Field {
	return []Field{
		{Key: keyName, Label: "Server name", Kind: FieldText, Required: true, Max: 40,
			Help: "What everyone sees in Home Tools and ZimaOS.", Default: info.Name},
		{Key: keyMemory, Label: "Memory", Kind: FieldNumber, Unit: "MB", Advanced: true,
			Default: strconv.Itoa(info.MemoryMB), Min: info.MinMemoryMB, Max: 32768,
			Help: "The most memory the server may use. More helps with many players or mods."},
		{Key: keyCPUs, Label: "CPU cores", Kind: FieldNumber, Advanced: true, Default: "0", Min: 0, Max: 16,
			Help: "The most CPU cores it may use. 0 = no limit."},
	}
}

// allFields is what the wizard shows for a: common settings, then the game's.
func allFields(a Adapter) []Field {
	return append(commonFields(a.Info()), a.Fields()...)
}

// checkValues checks raw against fields and returns every field's value,
// with defaults for missing ones. Unknown keys are refused (like JSON
// bodies, #20): a typo must not silently deploy a default.
func checkValues(fields []Field, raw map[string]string) (Values, error) {
	for k := range raw {
		if !slices.ContainsFunc(fields, func(f Field) bool { return f.Key == k }) {
			return nil, fmt.Errorf("%w: unknown setting %q", ErrInvalid, k)
		}
	}
	out := make(Values, len(fields))
	for _, f := range fields {
		val, ok := raw[f.Key]
		if !ok {
			val = f.Default
		}
		if f.Kind != FieldPassword {
			val = strings.TrimSpace(val)
		}
		if err := checkValue(f, val); err != nil {
			return nil, err
		}
		out[f.Key] = val
	}
	return out, nil
}

func checkValue(f Field, val string) error {
	bad := func(format string, a ...any) error {
		return fmt.Errorf("%w: %s %s", ErrInvalid, f.Label, fmt.Sprintf(format, a...))
	}
	if val == "" {
		if f.Required {
			return bad("is required")
		}
		if f.Kind == FieldText || f.Kind == FieldPassword {
			return nil
		}
	}
	if strings.ContainsAny(val, "\x00\r\n") {
		return bad("can't contain line breaks")
	}
	switch f.Kind {
	case FieldText, FieldPassword:
		if f.Max > 0 && len([]rune(val)) > f.Max {
			return bad("can be at most %d characters", f.Max)
		}
		if f.Pattern != nil && !f.Pattern.MatchString(val) {
			return bad("%s", f.PatternHelp)
		}
	case FieldNumber:
		n, err := strconv.Atoi(val)
		if err != nil {
			return bad("must be a whole number")
		}
		if n < f.Min || (f.Max > 0 && n > f.Max) {
			return bad("must be between %d and %d", f.Min, f.Max)
		}
	case FieldToggle:
		if val != "true" && val != "false" {
			return bad("must be on or off")
		}
	case FieldSelect:
		if !slices.ContainsFunc(f.Options, func(o Option) bool { return o.Value == val }) {
			return bad("has no choice %q", val)
		}
	default:
		return bad("has an unknown kind %q", f.Kind)
	}
	return nil
}

// onOff is a toggle's value in the review step.
func onOff(b bool) string {
	if b {
		return "On"
	}
	return "Off"
}

// optionLabel is a select value's label, for the review step.
func optionLabel(fields []Field, key, val string) string {
	for _, f := range fields {
		if f.Key != key {
			continue
		}
		for _, o := range f.Options {
			if o.Value == val {
				return o.Label
			}
		}
	}
	return val
}

// setOrNone is an optional password in the review step.
func setOrNone(password string) string {
	if password != "" {
		return "Set (hidden)"
	}
	return "None"
}
