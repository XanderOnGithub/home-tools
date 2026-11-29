package games

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// valheimAdapter creates dedicated servers with lloesche/valheim-server:
// it installs and updates the game through SteamCMD on start, saves the
// world on stop, and keeps worlds and admin lists in /config.
// Docs: https://github.com/lloesche/valheim-server-docker
type valheimAdapter struct{}

const valheimImage = "lloesche/valheim-server"

func (valheimAdapter) Info() GameInfo {
	return GameInfo{
		ID: GameValheim, Name: "Valheim", Tagline: "A dedicated server for your Viking world, with crossplay for Xbox and Game Pass.",
		Keywords: []string{"viking", "steam", "crossplay", "xbox"},
		Image:    valheimImage + ":latest", MemoryMB: 4096, MinMemoryMB: 2048,
		Images: []string{valheimImage, "ghcr.io/lloesche/valheim-server", "mbround18/valheim", "mbround18/valheim-docker"},
	}
}

// valheimWorld is a world (save file) name: Valheim stores it as
// <name>.db, so letters, digits, - and _ only.
var valheimWorld = regexp.MustCompile(`^[A-Za-z0-9_-]{1,32}$`)

// valheimText keeps names and passwords free of characters the image's
// start script would trip over.
var valheimText = regexp.MustCompile(`^[^\\$"'` + "`" + `]*$`)

func (valheimAdapter) Fields() []Field {
	return []Field{
		{Key: "world", Label: "World name", Kind: FieldText, Default: "Dedicated", Required: true, Max: 32,
			Pattern: valheimWorld, PatternHelp: "can use letters, digits, - and _ only",
			Help: "The save file. A new name makes a new world."},
		{Key: "password", Label: "Server password", Kind: FieldPassword, Required: true, Max: 32,
			Pattern: valheimText, PatternHelp: "can't contain quotes, backslashes or $",
			Help: "At least 5 characters, and not part of the server name (Valheim's rules)."},
		{Key: "public", Label: "List in the community browser", Kind: FieldToggle, Default: "false",
			Help: "Off: friends join by address. On: anyone can find it (they still need the password)."},
		{Key: "crossplay", Label: "Crossplay", Kind: FieldToggle, Default: "false",
			Help: "Lets Xbox and Game Pass players join. Players get a join code instead of using the address."},
		{Key: "port", Label: "Game port", Kind: FieldNumber, Default: "2456", Min: 1024, Max: 65534, Port: true, Advanced: true,
			Help: "Uses this port and the next one (UDP). Each server needs its own pair."},
	}
}

func (a valheimAdapter) Build(v Values) (Build, error) {
	name, pass := v.Str(keyName), v.Str("password")
	switch {
	case !valheimText.MatchString(name):
		return Build{}, fmt.Errorf("%w: Server name can't contain quotes, backslashes or $", ErrInvalid)
	case len(pass) < 5:
		return Build{}, fmt.Errorf("%w: Server password must be at least 5 characters", ErrInvalid)
	case strings.Contains(strings.ToLower(name), strings.ToLower(pass)):
		return Build{}, fmt.Errorf("%w: Valheim won't start when the server name contains the password", ErrInvalid)
	}
	port := v.Int("port")
	env := map[string]string{
		"SERVER_NAME":   name,
		"WORLD_NAME":    v.Str("world"),
		"SERVER_PASS":   pass,
		"SERVER_PORT":   strconv.Itoa(port),
		"SERVER_PUBLIC": strconv.FormatBool(v.Bool("public")),
	}
	if v.Bool("crossplay") {
		env["SERVER_ARGS"] = "-crossplay"
	}
	return Build{
		Image: a.Info().Image,
		Env:   env,
		Ports: []Port{
			{Number: port, Protocol: "udp", Label: "Game"},
			{Number: port + 1, Protocol: "udp", Label: "Steam query"},
		},
		Volumes:  []Volume{{Sub: "config", Target: "/config"}, {Sub: "server", Target: "/opt/valheim"}},
		ReadyLog: "Game server connected",
		// The first start downloads the game (about 1 GB) through SteamCMD.
		ReadyMinutes: 30,
		Server:       Server{Query: hostGateway + ":" + strconv.Itoa(port+1)},
		Summary: []Row{
			{Label: "World", Value: v.Str("world")},
			{Label: "Password", Value: "Set (hidden)"},
			{Label: "In the community browser", Value: onOff(v.Bool("public"))},
			{Label: "Crossplay", Value: onOff(v.Bool("crossplay"))},
		},
	}, nil
}
