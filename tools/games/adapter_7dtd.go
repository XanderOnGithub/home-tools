package games

// sevenDaysAdapter creates 7 Days to Die servers with vinanrra/7dtd-server,
// which runs LinuxGSM: the first start installs the game through
// SteamCMD, then it tails the game's console log to the container's log.
// Name, password, players and world live in the game's own
// serverfiles/sdtdserver.xml (LinuxGSM makes it at install), not in
// environment variables, so the wizard only asks what the image takes;
// everything else is edited in that file. The ports are the game's
// defaults (26900–26902), which sdtdserver.xml also holds, so one server
// per machine until there's a settings editor.
// Docs: https://github.com/vinanrra/Docker-7DaysToDie
type sevenDaysAdapter struct{}

const sevenDaysImage = "vinanrra/7dtd-server"

func (sevenDaysAdapter) Info() GameInfo {
	return GameInfo{
		ID: GameSevenDays, Name: "7 Days to Die", Tagline: "Scavenge, build and hold your base against the horde every seventh night.",
		Keywords: []string{"7dtd", "seven", "zombies", "horde", "survival", "steam"},
		Image:    sevenDaysImage + ":latest", MemoryMB: 6144, MinMemoryMB: 4096,
		Images: []string{sevenDaysImage},
	}
}

func (sevenDaysAdapter) Fields() []Field {
	return []Field{
		{Key: "version", Label: "Game version", Kind: FieldSelect, Default: "stable", Options: []Option{
			{Value: "stable", Label: "Stable", Help: "The released game. Players on the default Steam branch can join."},
			{Value: "latest_experimental", Label: "Experimental", Help: "The newest test build. Players need the same Steam beta."},
		}},
		{Key: "backup", Label: "Nightly backups", Kind: FieldToggle, Default: "true",
			Help: "LinuxGSM backs up the world at 5 AM and keeps the last 7."},
		{Key: "monitor", Label: "Restart if it crashes", Kind: FieldToggle, Default: "true"},
	}
}

func (a sevenDaysAdapter) Build(v Values) (Build, error) {
	yes := func(b bool) string {
		if b {
			return "YES"
		}
		return "NO"
	}
	return Build{
		Image: a.Info().Image,
		Env: map[string]string{
			"START_MODE": "1", // install if needed, then start
			"VERSION":    v.Str("version"),
			"BACKUP":     yes(v.Bool("backup")),
			"BACKUP_MAX": "7",
			"MONITOR":    yes(v.Bool("monitor")),
			// The image runs the game as this user and gives it the folders.
			"PUID": "1000",
			"PGID": "1000",
		},
		Ports: []Port{
			{Number: 26900, Protocol: "tcp", Label: "Game"},
			{Number: 26900, Protocol: "udp", Label: "Game"},
			{Number: 26901, Protocol: "udp", Label: "Game"},
			{Number: 26902, Protocol: "udp", Label: "Game"},
		},
		Volumes: []Volume{
			{Sub: "saves", Target: "/home/sdtdserver/.local/share/7DaysToDie"},
			{Sub: "server", Target: "/home/sdtdserver/serverfiles"},
			{Sub: "lgsm-config", Target: "/home/sdtdserver/lgsm/config-lgsm/sdtdserver"},
			{Sub: "backups", Target: "/home/sdtdserver/lgsm/backup"},
			{Sub: "logs", Target: "/home/sdtdserver/log"},
		},
		ReadyLog: "StartGame done",
		// The first start downloads the game (several GB) through SteamCMD.
		ReadyMinutes: 60,
		Summary: []Row{
			{Label: "Version", Value: optionLabel(a.Fields(), "version", v.Str("version"))},
			{Label: "Nightly backups", Value: onOff(v.Bool("backup"))},
			{Label: "Restart if it crashes", Value: onOff(v.Bool("monitor"))},
			{Label: "Name, password, players", Value: "In server/sdtdserver.xml, after the first start"},
		},
	}, nil
}
