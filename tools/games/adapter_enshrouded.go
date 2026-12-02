package games

import (
	"fmt"
	"regexp"
	"strconv"
)

// enshroudedAdapter creates Enshrouded servers with
// sknnr/enshrouded-dedicated-server: the Windows server under Proton,
// installed through SteamCMD on every start. The image writes name,
// password, slots and port into enshrouded_server.json (the password goes
// to every user group). It runs as 10000:10000, so its save folder must
// belong to that user before the first start (Build.Owner). One UDP
// port carries the game and Steam's query (A2S), which gives the player
// count. Docs: https://github.com/jsknnr/enshrouded-server
type enshroudedAdapter struct{}

const enshroudedImage = "sknnr/enshrouded-dedicated-server"

func (enshroudedAdapter) Info() GameInfo {
	return GameInfo{
		ID: GameEnshrouded, Name: "Enshrouded", Tagline: "Build and explore a voxel world swallowed by the Shroud, up to 16 together.",
		Keywords: []string{"voxel", "survival", "steam", "proton"},
		Image:    enshroudedImage + ":latest", MemoryMB: 8192, MinMemoryMB: 6144,
		Images: []string{enshroudedImage, "mornedhels/enshrouded-server"},
	}
}

// enshroudedText keeps names and passwords free of characters the start
// script would trip over.
var enshroudedText = regexp.MustCompile(`^[^\\$"'` + "`" + `]*$`)

func (enshroudedAdapter) Fields() []Field {
	return []Field{
		{Key: "password", Label: "Server password", Kind: FieldPassword, Required: true, Max: 32,
			Pattern: enshroudedText, PatternHelp: "can't contain quotes, backslashes or $",
			Help: "Without one the server is open to anyone who finds it."},
		{Key: "slots", Label: "Max players", Kind: FieldNumber, Default: "16", Min: 1, Max: 16},
		{Key: "port", Label: "Game port", Kind: FieldNumber, Default: "15637", Min: 1024, Max: 65535, Port: true, Advanced: true,
			Help: "UDP. Each server needs its own."},
	}
}

func (a enshroudedAdapter) Build(v Values) (Build, error) {
	if !enshroudedText.MatchString(v.Str(keyName)) {
		return Build{}, fmt.Errorf("%w: Server name can't contain quotes, backslashes or $", ErrInvalid)
	}
	port := v.Int("port")
	return Build{
		Image: a.Info().Image,
		Env: map[string]string{
			"SERVER_NAME":     v.Str(keyName),
			"SERVER_PASSWORD": v.Str("password"),
			"SERVER_SLOTS":    v.Str("slots"),
			"PORT":            strconv.Itoa(port),
		},
		Ports:   []Port{{Number: port, Protocol: "udp", Label: "Game"}},
		Volumes: []Volume{{Sub: "savegame", Target: "/home/steam/enshrouded/savegame"}},
		Owner:   &Owner{UID: 10000, GID: 10000},
		// "Server is up and listening on UDP port 15637", from the image.
		ReadyLog: "Server is up and listening",
		// Every start updates the game through SteamCMD; the first downloads it.
		ReadyMinutes: 30,
		Server:       Server{Query: hostGateway + ":" + strconv.Itoa(port)},
		Summary: []Row{
			{Label: "Password", Value: "Set (hidden)"},
			{Label: "Max players", Value: v.Str("slots")},
		},
	}, nil
}
