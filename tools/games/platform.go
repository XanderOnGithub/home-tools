package games

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// platform is what a Minecraft server runs, which decides what can be
// added to it (decision #70): plugins for Paper and friends, mods for
// Fabric/Forge/NeoForge, datapacks and a resource pack for everyone.
type platform struct {
	Software string `json:"software"`          // paper | purpur | fabric | forge | neoforge | vanilla
	Version  string `json:"version,omitempty"` // "1.21.4"; "" = unknown
	Kind     string `json:"kind,omitempty"`    // "plugin" | "mod" | "" (vanilla: none)
	Folder   string `json:"-"`                 // "plugins" | "mods"
	// Loaders are Modrinth's loader names this server runs: a Paper server
	// runs Paper, Spigot and Bukkit plugins.
	Loaders []string `json:"loaders,omitempty"`
}

var softwares = map[string]platform{
	"paper":    {Software: "paper", Kind: "plugin", Folder: "plugins", Loaders: []string{"paper", "spigot", "bukkit"}},
	"purpur":   {Software: "purpur", Kind: "plugin", Folder: "plugins", Loaders: []string{"purpur", "paper", "spigot", "bukkit"}},
	"fabric":   {Software: "fabric", Kind: "mod", Folder: "mods", Loaders: []string{"fabric"}},
	"forge":    {Software: "forge", Kind: "mod", Folder: "mods", Loaders: []string{"forge"}},
	"neoforge": {Software: "neoforge", Kind: "mod", Folder: "mods", Loaders: []string{"neoforge"}},
	"vanilla":  {Software: "vanilla"},
}

// The game names its version near the top of every log.
var startingVersion = regexp.MustCompile(`Starting minecraft server version (\S+)`)

// mcVersion is the plain release, "1.21.4"; snapshots and odd strings
// aren't Modrinth game versions, so they count as unknown.
var mcVersion = regexp.MustCompile(`^1\.\d+(\.\d+)?$`)

// detectPlatform works out the software and version: what the wizard
// chose for servers Home Tools made (#66), else clues in the folder (the
// plugins or mods folder, loader libraries), and the version from the
// latest log, which every server writes on start.
func detectPlatform(srv Server, dir string) platform {
	p := softwares["vanilla"]
	if m := srv.Managed; m != nil {
		if s, ok := softwares[strings.ToLower(m.Settings["type"])]; ok {
			p = s
		}
		if v := m.Settings["version"]; mcVersion.MatchString(v) {
			p.Version = v
		}
	} else {
		exists := func(rel string) bool { _, err := os.Stat(filepath.Join(dir, rel)); return err == nil }
		switch {
		case exists("purpur.yml"):
			p = softwares["purpur"]
		case exists("plugins") || exists("bukkit.yml") || exists("spigot.yml"):
			p = softwares["paper"]
		case exists("libraries/net/neoforged"):
			p = softwares["neoforge"]
		case exists("libraries/net/minecraftforge"):
			p = softwares["forge"]
		case exists(".fabric") || exists("fabric-server-launcher.properties") || exists("fabric-server-launch.jar"):
			p = softwares["fabric"]
		}
	}
	if p.Version == "" {
		p.Version = logVersion(dir)
	}
	p.Loaders = append([]string(nil), p.Loaders...)
	return p
}

// logVersion reads the version from the start of logs/latest.log.
func logVersion(dir string) string {
	f, err := os.Open(filepath.Join(dir, "logs", "latest.log"))
	if err != nil {
		return ""
	}
	defer f.Close()
	head, _ := io.ReadAll(io.LimitReader(f, 256<<10))
	if m := startingVersion.FindSubmatch(head); m != nil && mcVersion.Match(bytes.TrimSpace(m[1])) {
		return string(m[1])
	}
	return ""
}
