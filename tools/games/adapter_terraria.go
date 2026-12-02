package games

import (
	"fmt"
	"regexp"
	"strconv"
)

// terrariaAdapter creates Terraria servers in two flavors, picked in the
// wizard (Xander, 2026-11-29):
//
//   - Vanilla: ryshe/terraria:vanilla-latest, the official server. World,
//     players and password are command-line flags (bootstrap.sh passes
//     its arguments on); -autocreate makes the world on the first start
//     and loads it after. It reads commands from stdin and quits when
//     there's none, hence Console (the README's tty + stdin_open).
//     Docs: https://github.com/ryansheehan/terraria
//   - tModLoader: jacobsmile/tmodloader1.4, mods from the Steam Workshop
//     by ID. Everything is an environment variable; world, mods and
//     configs live in /data. Players launch tModLoader from Steam.
//     Docs: https://github.com/JACOBSMILE/tmodloader1.4
//
// TShock (ryshe's :latest) isn't offered: its builds trail the game's
// releases, and players on a newer client can't join.
type terrariaAdapter struct{}

const (
	terrariaImage = "ryshe/terraria"
	tmodImage     = "jacobsmile/tmodloader1.4"
)

func (terrariaAdapter) Info() GameInfo {
	return GameInfo{
		ID: GameTerraria, Name: "Terraria", Tagline: "Dig, build and fight bosses together: the official server, or tModLoader for mods.",
		Keywords: []string{"tmodloader", "mods", "workshop", "2d", "sandbox"},
		Image:    terrariaImage + ":vanilla-latest", MemoryMB: 2048, MinMemoryMB: 1024,
		Images: []string{terrariaImage, tmodImage},
	}
}

// terrariaWorld is a world (save file) name: <name>.wld.
var terrariaWorld = regexp.MustCompile(`^[A-Za-z0-9_-]{1,32}$`)

// terrariaText keeps passwords and seeds free of characters a start
// script would trip over.
var terrariaText = regexp.MustCompile(`^[^\\$"'` + "`" + `]*$`)

// workshopIDs is a comma-separated list of Steam Workshop item IDs.
var workshopIDs = regexp.MustCompile(`^(\d{1,12}(,\s*\d{1,12})*)?$`)

func (terrariaAdapter) Fields() []Field {
	return []Field{
		{Key: "flavor", Label: "Server", Kind: FieldSelect, Default: "vanilla", Options: []Option{
			{Value: "vanilla", Label: "Vanilla", Help: "The official server. Players join from Terraria."},
			{Value: "tmodloader", Label: "tModLoader", Help: "Mods from the Steam Workshop. Players launch tModLoader from Steam."},
		}},
		{Key: "world", Label: "World name", Kind: FieldText, Default: "World", Required: true, Max: 32,
			Pattern: terrariaWorld, PatternHelp: "can use letters, digits, - and _ only",
			Help: "The save file. A new name makes a new world on the first start."},
		{Key: "size", Label: "World size", Kind: FieldSelect, Default: "2", Options: []Option{
			{Value: "1", Label: "Small"}, {Value: "2", Label: "Medium"}, {Value: "3", Label: "Large"},
		}, Help: "Only used when the world is made."},
		{Key: "difficulty", Label: "Difficulty", Kind: FieldSelect, Default: "0", Options: []Option{
			{Value: "3", Label: "Journey"}, {Value: "0", Label: "Classic"},
			{Value: "1", Label: "Expert"}, {Value: "2", Label: "Master"},
		}, Help: "Only used when the world is made."},
		{Key: "max_players", Label: "Max players", Kind: FieldNumber, Default: "8", Min: 1, Max: 255},
		{Key: "password", Label: "Server password", Kind: FieldPassword, Max: 32,
			Pattern: terrariaText, PatternHelp: "can't contain quotes, backslashes or $",
			Help: "Empty = anyone on your network can join."},
		{Key: "mods", Label: "Workshop mods (tModLoader)", Kind: FieldText, Max: 500,
			Pattern: workshopIDs, PatternHelp: "must be Workshop IDs separated by commas",
			Help: "The number at the end of each mod's Workshop link, separated by commas. Downloaded and turned on at start."},
		{Key: "port", Label: "Game port", Kind: FieldNumber, Default: "7777", Min: 1024, Max: 65535, Port: true, Advanced: true,
			Help: "What players add after the address. Each server needs its own."},
	}
}

func (a terrariaAdapter) Build(v Values) (Build, error) {
	port := strconv.Itoa(v.Int("port"))
	pass, mods := v.Str("password"), v.Str("mods")
	b := Build{
		Ports:    []Port{{Number: v.Int("port"), Protocol: "tcp", Label: "Game"}},
		ReadyLog: "Server started",
		Summary: []Row{
			{Label: "Server", Value: optionLabel(a.Fields(), "flavor", v.Str("flavor"))},
			{Label: "World", Value: v.Str("world")},
			{Label: "World size", Value: optionLabel(a.Fields(), "size", v.Str("size"))},
			{Label: "Difficulty", Value: optionLabel(a.Fields(), "difficulty", v.Str("difficulty"))},
			{Label: "Max players", Value: v.Str("max_players")},
			{Label: "Password", Value: setOrNone(pass)},
		},
	}
	switch v.Str("flavor") {
	case "tmodloader":
		if pass == "" {
			pass = "N/A" // the image's word for "no password" (its default is "docker")
		}
		b.Image = tmodImage + ":latest"
		b.Env = map[string]string{
			"TMOD_WORLDNAME":  v.Str("world"),
			"TMOD_WORLDSIZE":  v.Str("size"),
			"TMOD_DIFFICULTY": v.Str("difficulty"),
			"TMOD_MAXPLAYERS": v.Str("max_players"),
			"TMOD_PASS":       pass,
			"TMOD_PORT":       port,
		}
		if mods != "" {
			b.Env["TMOD_AUTODOWNLOAD"] = mods
			b.Env["TMOD_ENABLEDMODS"] = mods
			b.Summary = append(b.Summary, Row{Label: "Workshop mods", Value: mods})
		}
		b.Volumes = []Volume{{Sub: "data", Target: "/data"}}
		b.ReadyMinutes = 20 // downloads tModLoader's server and the mods
	default:
		if mods != "" {
			return Build{}, fmt.Errorf("%w: Workshop mods need the tModLoader server", ErrInvalid)
		}
		const worlds = "/root/.local/share/Terraria/Worlds"
		b.Image = terrariaImage + ":vanilla-latest"
		b.Command = []string{
			"-world", worlds + "/" + v.Str("world") + ".wld",
			"-autocreate", v.Str("size"),
			"-worldname", v.Str("world"),
			"-difficulty", v.Str("difficulty"),
			"-maxplayers", v.Str("max_players"),
			"-port", port,
		}
		if pass != "" {
			b.Command = append(b.Command, "-password", pass)
		}
		b.Console = true
		b.Volumes = []Volume{{Sub: "worlds", Target: worlds}, {Sub: "config", Target: "/config"}}
		b.ReadyMinutes = 10 // making a large world takes a few minutes
	}
	return b, nil
}
