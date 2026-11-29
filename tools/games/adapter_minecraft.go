package games

import (
	"crypto/rand"
	"fmt"
	"regexp"
	"strconv"
)

// minecraftAdapter creates Java Edition servers with itzg/minecraft-server,
// the de facto image: one TYPE setting switches between Vanilla, Paper,
// Purpur, Fabric, Forge and NeoForge, and it downloads the right server
// on first start. Docs: https://docker-minecraft-server.readthedocs.io
type minecraftAdapter struct{}

const minecraftImage = "itzg/minecraft-server"

func (minecraftAdapter) Info() GameInfo {
	return GameInfo{
		ID: GameMinecraft, Name: "Minecraft", Tagline: "Java Edition: vanilla, plugins (Paper, Purpur) or mods (Fabric, Forge, NeoForge).",
		Keywords: []string{"java", "paper", "purpur", "fabric", "forge", "neoforge", "mods", "plugins"},
		Image:    minecraftImage + ":latest", MemoryMB: 4096, MinMemoryMB: 1536,
		Images: []string{minecraftImage, "ghcr.io/itzg/minecraft-server"},
	}
}

// minecraftVersion is "LATEST", "SNAPSHOT" or a release like 1.21.4.
var minecraftVersion = regexp.MustCompile(`^(LATEST|SNAPSHOT|1\.\d{1,2}(\.\d{1,2})?)$`)

// motdText keeps the message of the day to printable text without
// characters a properties file or shell would treat specially.
var motdText = regexp.MustCompile(`^[^\\$"'` + "`" + `]*$`)

// seedText is a world seed: a number or a word, as Minecraft accepts.
var seedText = regexp.MustCompile(`^-?[A-Za-z0-9_]*$`)

func (minecraftAdapter) Fields() []Field {
	return []Field{
		{Key: "type", Label: "Server software", Kind: FieldSelect, Default: "PAPER", Options: []Option{
			{Value: "VANILLA", Label: "Vanilla", Help: "Plain Minecraft, exactly as Mojang ships it."},
			{Value: "PAPER", Label: "Paper", Help: "Faster than vanilla and runs plugins. A good default."},
			{Value: "PURPUR", Label: "Purpur", Help: "Paper with more settings to tweak; runs plugins."},
			{Value: "FABRIC", Label: "Fabric", Help: "Lightweight mods. Players need the same mods."},
			{Value: "FORGE", Label: "Forge", Help: "The classic mod loader, for big modpacks."},
			{Value: "NEOFORGE", Label: "NeoForge", Help: "Forge's successor, for newer modpacks."},
		}},
		{Key: "version", Label: "Minecraft version", Kind: FieldText, Default: "LATEST", Max: 16,
			Pattern: minecraftVersion, PatternHelp: "must be LATEST, SNAPSHOT or a release like 1.21.4",
			Help: "LATEST follows new releases; a number like 1.21.4 stays on it (mods need a fixed one)."},
		{Key: "max_players", Label: "Max players", Kind: FieldNumber, Default: "10", Min: 1, Max: 100},
		{Key: "difficulty", Label: "Difficulty", Kind: FieldSelect, Default: "normal", Options: []Option{
			{Value: "peaceful", Label: "Peaceful"}, {Value: "easy", Label: "Easy"},
			{Value: "normal", Label: "Normal"}, {Value: "hard", Label: "Hard"},
		}},
		{Key: "mode", Label: "Game mode", Kind: FieldSelect, Default: "survival", Options: []Option{
			{Value: "survival", Label: "Survival"}, {Value: "creative", Label: "Creative"},
			{Value: "adventure", Label: "Adventure"},
		}},
		{Key: "whitelist", Label: "Only invited players", Kind: FieldToggle, Default: "true",
			Help: "Only players on the whitelist can join. Add them on the server page."},
		{Key: "port", Label: "Game port", Kind: FieldNumber, Default: "25565", Min: 1024, Max: 65535, Port: true, Advanced: true,
			Help: "What players add after the address. Each server needs its own."},
		{Key: "rcon_port", Label: "Admin port (RCON)", Kind: FieldNumber, Default: "25575", Min: 1024, Max: 65535, Port: true, Advanced: true,
			Help: "Home Tools runs commands and sees who's online through it. Never forward it on your router."},
		{Key: "motd", Label: "Message of the day", Kind: FieldText, Max: 59, Advanced: true,
			Pattern: motdText, PatternHelp: "can't contain quotes, backslashes or $",
			Help: "Shown under the name in the server list."},
		{Key: "seed", Label: "World seed", Kind: FieldText, Max: 32, Advanced: true,
			Pattern: seedText, PatternHelp: "must be a number or a word (letters, digits, _)",
			Help: "Empty = a random world."},
		{Key: "online_mode", Label: "Check accounts with Mojang", Kind: FieldToggle, Default: "true", Advanced: true,
			Help: "Off lets players without a bought account join. Keep it on unless you know why."},
	}
}

func (a minecraftAdapter) Build(v Values) (Build, error) {
	port, rcon := v.Int("port"), v.Int("rcon_port")
	if port == rcon {
		return Build{}, fmt.Errorf("%w: the game port and the admin port must differ", ErrInvalid)
	}
	password := rand.Text() // 26 random base32 characters; stays on the server
	env := map[string]string{
		"EULA":             "TRUE", // Mojang's EULA: required to run a server at all
		"TYPE":             v.Str("type"),
		"VERSION":          v.Str("version"),
		"MAX_PLAYERS":      v.Str("max_players"),
		"DIFFICULTY":       v.Str("difficulty"),
		"MODE":             v.Str("mode"),
		"ONLINE_MODE":      strconv.FormatBool(v.Bool("online_mode")),
		"ENABLE_WHITELIST": strconv.FormatBool(v.Bool("whitelist")),
		"ENABLE_RCON":      "true",
		"RCON_PASSWORD":    password,
		"RCON_PORT":        strconv.Itoa(rcon),
		"SERVER_PORT":      strconv.Itoa(port),
		// The JVM's heap; the container's limit (memory_mb) adds room for
		// Java itself, so the heap is the limit minus a quarter.
		"MEMORY": strconv.Itoa(v.Int(keyMemory)*3/4) + "M",
	}
	if m := v.Str("motd"); m != "" {
		env["MOTD"] = m
	}
	if s := v.Str("seed"); s != "" {
		env["SEED"] = s
	}
	fields := a.Fields()
	return Build{
		Image: a.Info().Image,
		Env:   env,
		Ports: []Port{
			{Number: port, Protocol: "tcp", Label: "Game"},
			{Number: rcon, Protocol: "tcp", Label: "Admin (RCON)"},
		},
		Volumes:  []Volume{{Sub: "data", Target: "/data"}},
		ReadyLog: `Done (`, // `Done (12.3s)! For help, type "help"`
		// The first start downloads the server (and the loader for mods).
		ReadyMinutes: 15,
		Server:       Server{Query: hostGateway + ":" + strconv.Itoa(rcon), RCONPassword: password},
		Summary: []Row{
			{Label: "Software", Value: optionLabel(fields, "type", v.Str("type"))},
			{Label: "Version", Value: versionLabel(v.Str("version"))},
			{Label: "Max players", Value: v.Str("max_players")},
			{Label: "Difficulty", Value: optionLabel(fields, "difficulty", v.Str("difficulty"))},
			{Label: "Game mode", Value: optionLabel(fields, "mode", v.Str("mode"))},
			{Label: "Only invited players", Value: onOff(v.Bool("whitelist"))},
		},
	}, nil
}

func versionLabel(v string) string {
	switch v {
	case "LATEST":
		return "Latest release"
	case "SNAPSHOT":
		return "Latest snapshot"
	}
	return v
}
