package games

import (
	"crypto/rand"
	"fmt"
	"regexp"
	"strconv"
)

// zomboidAdapter creates Project Zomboid servers with
// danixu86/project-zomboid-dedicated-server (Build 42, the stable build).
// It runs as root and hands its folders to its own user, keeps
// everything in /home/steam/Zomboid, and writes RCONPASSWORD into the
// server's .ini; the RCON port stays the game's default 27015.
// Docs: https://github.com/Danixu/project-zomboid-server-docker
type zomboidAdapter struct{}

const (
	zomboidImage    = "danixu86/project-zomboid-dedicated-server"
	zomboidRCONPort = 27015 // the .ini's RCONPort; the image has no setting for it
)

func (zomboidAdapter) Info() GameInfo {
	return GameInfo{
		ID: GameZomboid, Name: "Project Zomboid", Tagline: "Survive the zombie apocalypse together in Knox County.",
		Keywords: []string{"zomboid", "pz", "zombies", "survival", "steam"},
		Image:    zomboidImage + ":latest", MemoryMB: 4096, MinMemoryMB: 2048,
		Images: []string{zomboidImage, "renegademaster/zomboid-dedicated-server", "afey/zomboid"},
	}
}

// zomboidName is the save's name: the image warns that spaces or special
// characters break the admin account.
var zomboidName = regexp.MustCompile(`^[A-Za-z0-9_-]{1,32}$`)

// zomboidText keeps names and passwords free of characters the start
// script or the .ini would trip over.
var zomboidText = regexp.MustCompile(`^[^\\$"'` + "`" + `=]*$`)

func (zomboidAdapter) Fields() []Field {
	return []Field{
		{Key: "save", Label: "Save name", Kind: FieldText, Default: "servertest", Required: true, Max: 32,
			Pattern: zomboidName, PatternHelp: "can use letters, digits, - and _ only",
			Help: "The world's save. A new name starts a new world."},
		{Key: "preset", Label: "Starting rules", Kind: FieldSelect, Default: "Apocalypse", Options: []Option{
			{Value: "Apocalypse", Label: "Apocalypse", Help: "The standard game."},
			{Value: "Survivor", Label: "Survivor", Help: "Harder: fewer supplies, tougher zombies."},
			{Value: "Builder", Label: "Builder", Help: "Fewer zombies; for building."},
			{Value: "Beginner", Label: "Beginner", Help: "More forgiving."},
			{Value: "SixMonthsLater", Label: "Six months later", Help: "No power or water, overgrown world."},
		}, Help: "The sandbox settings a new world starts with."},
		{Key: "admin_password", Label: "Admin password", Kind: FieldPassword, Required: true, Max: 32,
			Pattern: zomboidText, PatternHelp: "can't contain quotes, backslashes, = or $",
			Help: `For the in-game account "admin". At least 5 characters.`},
		{Key: "password", Label: "Server password", Kind: FieldPassword, Max: 32,
			Pattern: zomboidText, PatternHelp: "can't contain quotes, backslashes, = or $",
			Help: "Empty = anyone on your network can join."},
		{Key: "public", Label: "List in the server browser", Kind: FieldToggle, Default: "false",
			Help: "Off: friends join by address."},
		{Key: "port", Label: "Game port", Kind: FieldNumber, Default: "16261", Min: 1024, Max: 65534, Port: true, Advanced: true,
			Help: "Uses this port and the next one (UDP). Each server needs its own pair."},
		{Key: "steam_port", Label: "Steam ports", Kind: FieldNumber, Default: "8766", Min: 1024, Max: 65534, Port: true, Advanced: true,
			Help: "Uses this port and the next one (UDP)."},
	}
}

func (a zomboidAdapter) Build(v Values) (Build, error) {
	port, steam := v.Int("port"), v.Int("steam_port")
	if len(v.Str("admin_password")) < 5 {
		return Build{}, fmt.Errorf("%w: Admin password must be at least 5 characters", ErrInvalid)
	}
	if !zomboidText.MatchString(v.Str(keyName)) {
		return Build{}, fmt.Errorf("%w: Server name can't contain quotes, backslashes, = or $", ErrInvalid)
	}
	if steam <= port+1 && port <= steam+1 {
		return Build{}, fmt.Errorf("%w: the game ports and the Steam ports overlap", ErrInvalid)
	}
	rcon := rand.Text() // stays on the server, like Minecraft's
	env := map[string]string{
		"SERVERNAME":    v.Str("save"),
		"DISPLAYNAME":   v.Str(keyName),
		"SERVERPRESET":  v.Str("preset"),
		"ADMINUSERNAME": "admin",
		"ADMINPASSWORD": v.Str("admin_password"),
		"RCONPASSWORD":  rcon,
		"PUBLIC":        strconv.FormatBool(v.Bool("public")),
		"PORT":          strconv.Itoa(port),
		"UDPPORT":       strconv.Itoa(port + 1),
		"STEAMPORT1":    strconv.Itoa(steam),
		"STEAMPORT2":    strconv.Itoa(steam + 1),
		// The JVM's heap; the rest of the container's limit is Java's own.
		"MEMORY": strconv.Itoa(v.Int(keyMemory)*3/4) + "m",
	}
	if p := v.Str("password"); p != "" {
		env["PASSWORD"] = p
	}
	return Build{
		Image: a.Info().Image,
		Env:   env,
		Ports: []Port{
			{Number: port, Protocol: "udp", Label: "Game"},
			{Number: port + 1, Protocol: "udp", Label: "Game (direct)"},
			{Number: steam, Protocol: "udp", Label: "Steam"},
			{Number: steam + 1, Protocol: "udp", Label: "Steam"},
			{Number: zomboidRCONPort, Protocol: "tcp", Label: "Admin (RCON)"},
		},
		Volumes:  []Volume{{Sub: "data", Target: "/home/steam/Zomboid"}},
		ReadyLog: "SERVER STARTED", // "*** SERVER STARTED ****"
		// The image has the game; the first start builds the world.
		ReadyMinutes: 15,
		Server:       Server{Query: hostGateway + ":" + strconv.Itoa(zomboidRCONPort), RCONPassword: rcon},
		Summary: []Row{
			{Label: "Save", Value: v.Str("save")},
			{Label: "Starting rules", Value: optionLabel(a.Fields(), "preset", v.Str("preset"))},
			{Label: "Admin account", Value: "admin (password hidden)"},
			{Label: "Server password", Value: setOrNone(v.Str("password"))},
			{Label: "In the server browser", Value: onOff(v.Bool("public"))},
		},
	}, nil
}
