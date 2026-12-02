// Package games manages the household's game servers (Minecraft, Valheim),
// which run as Docker containers on the home server: status, start/stop/
// restart and live logs (decision #37). Which containers count as game
// servers is configured in files, one per server (data/games/servers/).
package games

import (
	"errors"
	"fmt"
	"net"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"time"

	"github.com/XanderOnGithub/home-tools/internal/jsonfile"
)

// Server is one game server, stored as servers/<id>.json. Container is the
// Docker container's name as `docker ps` shows it.
type Server struct {
	ID        string `json:"id"`
	Name      string `json:"name"` // shown in the UI, e.g. "Minecraft"
	Game      Game   `json:"game"`
	Container string `json:"container"`
	// Query is where to ask who's online, "host:port": Minecraft's RCON
	// port, Valheim's Steam query port. Empty = no player info.
	Query string `json:"query,omitempty"`
	// RCONPassword logs in to Minecraft's RCON. It stays on the server:
	// the API never sends it to a browser (see serverView).
	RCONPassword string `json:"rcon_password,omitempty"`
	// PermittedList is Valheim's permittedlist.txt as the Home Tools
	// container sees it (its folder mounted in), e.g.
	// "/valheim/config/adminlist/permittedlist.txt". Empty = no whitelist.
	PermittedList string `json:"permitted_list,omitempty"`
	// Files is the server's folder as the Home Tools container sees it:
	// Minecraft's has server.properties (e.g. "/DATA/AppData/summercraft/data"),
	// Valheim's is the image's /config (admin lists, worlds_local, bepinex).
	// Empty = the managed default (<storage>/data or <storage>/config,
	// decision #68), or none.
	Files    string `json:"files,omitempty"`
	Archived bool   `json:"archived,omitempty"`
	// Managed is set for servers Home Tools created (decision #66): which
	// ZimaOS app it is and how it was set up. Servers added by hand have none.
	Managed *Managed `json:"managed,omitempty"`
}

// Managed is what Home Tools knows about a server it created.
type Managed struct {
	App       string    `json:"app"`     // the ZimaOS app's ID (= the compose project name)
	Storage   string    `json:"storage"` // its folder on the server, e.g. /DATA/AppData/summercraft
	Image     string    `json:"image"`
	Ports     []Port    `json:"ports"`
	Settings  Values    `json:"settings"` // what the wizard chose, without passwords
	CreatedAt time.Time `json:"created_at"`
}

// Game says what's running, for icons now and game-specific features
// (players, console) later.
type Game string

const (
	GameMinecraft  Game = "minecraft"
	GameValheim    Game = "valheim"
	GameTerraria   Game = "terraria"
	GameZomboid    Game = "zomboid" // Project Zomboid
	GameSevenDays  Game = "7dtd"    // 7 Days to Die
	GameEnshrouded Game = "enshrouded"
)

var AllGames = []Game{GameMinecraft, GameValheim, GameTerraria, GameZomboid, GameSevenDays, GameEnshrouded}

// usesRCON says whether g's query address is an RCON port (which needs
// rcon_password): Minecraft and Project Zomboid.
func usesRCON(g Game) bool { return g == GameMinecraft || g == GameZomboid }

// ErrInvalid marks data that breaks a rule (HTTP 400).
var ErrInvalid = errors.New("invalid")

// containerName is Docker's own rule for names. Checking it also keeps the
// name safe to put in a Docker API URL path.
var containerName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]*$`)

// Validate checks s's own rules: a safe ID, a name, a known game, a valid
// container name, and a usable query address (Minecraft's needs a password).
func (s Server) Validate() error {
	if s.Query != "" {
		host, port, err := net.SplitHostPort(s.Query)
		if n, perr := strconv.Atoi(port); err != nil || host == "" || perr != nil || n < 1 || n > 65535 {
			return fmt.Errorf("%w server %s: query must be host:port, got %q", ErrInvalid, s.ID, s.Query)
		}
	}
	switch {
	case !jsonfile.ValidID(s.ID):
		return fmt.Errorf("%w server: bad ID %q", ErrInvalid, s.ID)
	case s.Name == "":
		return fmt.Errorf("%w server %s: missing name", ErrInvalid, s.ID)
	case !slices.Contains(AllGames, s.Game):
		return fmt.Errorf("%w server %s: unknown game %q", ErrInvalid, s.ID, s.Game)
	case !containerName.MatchString(s.Container):
		return fmt.Errorf("%w server %s: bad container name %q", ErrInvalid, s.ID, s.Container)
	case usesRCON(s.Game) && s.Query != "" && s.RCONPassword == "":
		return fmt.Errorf("%w server %s: the query (RCON) needs rcon_password", ErrInvalid, s.ID)
	case !usesRCON(s.Game) && s.RCONPassword != "":
		return fmt.Errorf("%w server %s: rcon_password is only for Minecraft and Project Zomboid", ErrInvalid, s.ID)
	case s.Managed != nil && (!jsonfile.ValidID(s.Managed.App) || !filepath.IsAbs(s.Managed.Storage)):
		return fmt.Errorf("%w server %s: managed needs an app ID and an absolute storage folder", ErrInvalid, s.ID)
	case s.Files != "" && (!filepath.IsAbs(s.Files) || filepath.Clean(s.Files) != s.Files):
		return fmt.Errorf("%w server %s: files must be an absolute, clean path to the server's folder (no / at the end), got %q", ErrInvalid, s.ID, s.Files)
	case s.PermittedList != "" && s.Game != GameValheim:
		return fmt.Errorf("%w server %s: permitted_list is only for Valheim", ErrInvalid, s.ID)
	// The app rewrites this file, so it must be exactly Valheim's list: an
	// absolute, clean path ending in permittedlist.txt, never any other file.
	case s.PermittedList != "" && (!filepath.IsAbs(s.PermittedList) ||
		filepath.Clean(s.PermittedList) != s.PermittedList ||
		filepath.Base(s.PermittedList) != permittedListName):
		return fmt.Errorf("%w server %s: permitted_list must be an absolute path to %s, got %q", ErrInvalid, s.ID, permittedListName, s.PermittedList)
	}
	return nil
}
