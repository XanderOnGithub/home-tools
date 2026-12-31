package discord

import (
	"encoding/json"
	"encoding/xml"
	"fmt"
	"strings"
	"time"
)

// All endpoints are fixed. Never turn a command argument into a URL or
// use the household Games client here. Second endpoints are EU overrides.
type provider struct{ id, name, link, url, eu string }

const steamCount = "https://api.steampowered.com/ISteamUserStats/GetNumberOfCurrentPlayers/v1/?appid="

var providers = []provider{
	{"steam", "Steam", "https://steamstat.us/", "https://api.steampowered.com/ISteamDirectory/GetCMListForConnect/v1/?cellid=0", ""},
	{"epic", "Epic Games", "https://status.epicgames.com/", "https://status.epicgames.com/api/v2/summary.json", ""},
	{"riot", "Riot Client", "https://status.riotgames.com/", "https://riot-client.secure.dyn.riotcdn.net/channels/public/x/status/keystonefoundationlive.json", ""},
	{"blizzard", "Blizzard / Battle.net", "https://us.support.blizzard.com/en/", "https://oauth.battle.net/.well-known/openid-configuration", ""},
	{"xbox", "Microsoft / Xbox", "https://support.xbox.com/en-US/xbox-live-status", "https://xnotify.xboxlive.com/servicestatusv6/US/en-US", "https://xnotify.xboxlive.com/servicestatusv6/GB/en-GB"},
	{"psn", "PlayStation", "https://status.playstation.com/", "https://status.playstation.com/data/statuses/region/SCEA.json", "https://status.playstation.com/data/statuses/region/SCEE.json"},
	{"nintendo", "Nintendo", "https://www.nintendo.co.jp/netinfo/en_US/", "https://www.nintendo.co.jp/netinfo/en_US/status.json", ""},
	{"league", "League of Legends", "https://status.riotgames.com/lol", "https://lol.secure.dyn.riotcdn.net/channels/public/x/status/na1.json", "https://lol.secure.dyn.riotcdn.net/channels/public/x/status/euw1.json"},
	{"valorant", "VALORANT", "https://status.riotgames.com/valorant", "https://valorant.secure.dyn.riotcdn.net/channels/public/x/status/na.json", "https://valorant.secure.dyn.riotcdn.net/channels/public/x/status/eu.json"},
	{"cs2", "Counter-Strike 2", "https://steamstat.us/", steamCount + "730", ""},
	{"poe2", "Path of Exile 2", "https://www.pathofexile.com/forum/view-forum/2212", steamCount + "2694490", ""},
	{"deadlock", "Deadlock", "https://deadlock-api.com/", "https://api.deadlock-api.com/v1/matches/active", ""},
	{"overwatch", "Overwatch", "https://us.support.blizzard.com/en/games/overwatch", steamCount + "2357570", ""},
	{"minecraft", "Minecraft", "https://help.minecraft.net/", "https://sessionserver.mojang.com/session/minecraft/profile/069a79f444e94726a5befca90e38aaf5", ""},
	{"tarkov", "Escape from Tarkov", "https://status.escapefromtarkov.com/", "https://status.escapefromtarkov.com/api/services", ""},
}

type health int

const (
	unknown health = iota
	clearFeed
	alert
	signalOnly
)

type report struct {
	state            health
	summary, details string
	at               time.Time
}

func notice(subject, detail string) report {
	return report{state: alert, summary: subject, details: detail}
}
func signal(subject, detail string) report {
	return report{state: signalOnly, summary: subject, details: detail}
}

// A successful response only means what that particular source measures.
// Unusable payloads and transport errors stay unknown.
func decodeReport(id string, eu bool, raw []byte, now time.Time) report {
	clear := report{state: clearFeed, summary: "No issues listed"}
	switch id {
	case "epic":
		var v struct {
			Status     struct{ Indicator, Description string }
			Incidents  []struct{ Name string }
			Planned    []struct{ Name string } `json:"scheduled_maintenances"`
			Components []struct{ Name, Status string }
		}
		if json.Unmarshal(raw, &v) != nil || len(v.Components) == 0 {
			return report{}
		}
		var notes []string
		for _, x := range v.Incidents {
			notes = append(notes, x.Name)
		}
		for _, x := range v.Components {
			if x.Name == "" || x.Status == "" {
				return report{}
			}
			if x.Status != "operational" {
				notes = append(notes, x.Name+" · "+strings.ReplaceAll(x.Status, "_", " "))
			}
		}
		switch v.Status.Indicator {
		case "none":
			if len(notes) > 0 {
				return notice("Service notice", strings.Join(notes, "\n"))
			}
		case "minor", "major", "critical", "maintenance":
			return notice(v.Status.Description, strings.Join(notes, "\n"))
		default:
			return report{}
		}
		if len(v.Planned) > 0 {
			clear.summary = "Planned maintenance"
			clear.details = v.Planned[0].Name
		}
		return clear
	case "riot", "league", "valorant":
		return riotReport(raw, id, eu)
	case "xbox":
		var v struct {
			State      string `xml:"Status>Overall>State"`
			Categories []struct {
				Name   string
				Status string `xml:"Status>Name"`
			} `xml:"CoreServices>Category"`
		}
		if xml.Unmarshal(raw, &v) != nil || len(v.Categories) == 0 {
			return report{}
		}
		var issues []string
		for _, c := range v.Categories {
			if c.Status == "" || c.Name == "" {
				return report{}
			}
			if c.Status != "None" {
				issues = append(issues, c.Name+" · "+c.Status)
			}
		}
		if v.State == "None" && len(issues) == 0 {
			return clear
		}
		if v.State != "" {
			return notice("Xbox notice", strings.Join(issues, "\n"))
		}
	case "psn":
		var v struct {
			Countries []struct {
				CountryCode string
				Status      []json.RawMessage
				Services    []struct {
					ServiceName string
					Status      []json.RawMessage
				}
			}
		}
		if json.Unmarshal(raw, &v) != nil {
			return report{}
		}
		country := "US"
		if eu {
			country = "GB"
		}
		for _, c := range v.Countries {
			if c.CountryCode != country || c.Status == nil || len(c.Services) == 0 {
				continue
			}
			var issues []string
			for _, s := range c.Services {
				if s.Status == nil || s.ServiceName == "" {
					return report{}
				}
				if len(s.Status) > 0 {
					issues = append(issues, s.ServiceName)
				}
			}
			if len(c.Status)+len(issues) > 0 {
				return notice("PSN notice", strings.Join(issues, ", "))
			}
			return clear
		}
	case "nintendo":
		type event struct {
			Status   string `json:"event_status"`
			Message  string
			Services []string
		}
		var v struct {
			Issues      []event `json:"operational_statuses"`
			Maintenance []event `json:"temporary_maintenances"`
		}
		if json.Unmarshal(raw, &v) != nil || v.Issues == nil || v.Maintenance == nil {
			return report{}
		}
		for _, item := range append(v.Issues, v.Maintenance...) {
			if item.Status == "" {
				return report{}
			}
			if item.Status != "3" {
				return notice("Network notice", strings.Join(item.Services, ", ")+" "+item.Message)
			}
		}
		return clear
	case "tarkov":
		var rows []struct {
			Name   string
			Status *int
		}
		if json.Unmarshal(raw, &rows) != nil || len(rows) == 0 {
			return report{}
		}
		var issues []string
		seen := false
		for _, s := range rows {
			if s.Status == nil || s.Name == "" {
				return report{}
			}
			if s.Name == "Matchmaking" {
				seen = true
			}
			if *s.Status != 0 {
				issues = append(issues, s.Name)
			}
		}
		if len(issues) > 0 {
			return notice("Service notice", strings.Join(issues, ", "))
		}
		if seen {
			clear.details = "Includes authentication, group lobby and matchmaking."
			return clear
		}
	case "steam":
		var v struct {
			Response struct {
				Success    bool
				Serverlist []struct{ Endpoint string }
			}
		}
		if json.Unmarshal(raw, &v) == nil && v.Response.Success && len(v.Response.Serverlist) > 0 && v.Response.Serverlist[0].Endpoint != "" {
			return signal("Directory reachable", "Steam returned connection servers. Sign-in, store and matchmaking are unverified.")
		}
	case "cs2", "poe2", "overwatch":
		var v struct {
			Response struct {
				Result  int
				Players int `json:"player_count"`
			}
		}
		if json.Unmarshal(raw, &v) == nil && v.Response.Result == 1 && v.Response.Players > 0 {
			return signal(playerCount(v.Response.Players)+" on Steam", "Steam player activity only. Login, queues and game server health are unknown.")
		}
	case "deadlock":
		var games []struct {
			Match int64 `json:"match_id"`
			Start int64 `json:"start_time"`
		}
		if json.Unmarshal(raw, &games) == nil {
			for _, g := range games {
				age := now.Sub(time.Unix(g.Start, 0))
				if g.Match > 0 && age >= 0 && age < time.Hour {
					return signal("Matches observed", "Community data from Deadlock API shows matches started within the last hour. Queue health is unknown.")
				}
			}
		}
	case "minecraft":
		var v struct{ ID string }
		if json.Unmarshal(raw, &v) == nil && v.ID == "069a79f444e94726a5befca90e38aaf5" {
			return signal("Java profiles reachable", "A fixed Mojang profile lookup succeeded. Realms, Bedrock and logins are unverified.")
		}
	case "blizzard":
		var v struct{ Issuer string }
		if json.Unmarshal(raw, &v) == nil && v.Issuer == "https://oauth.battle.net" {
			return signal("Login metadata only", "Battle.net published its sign-in configuration. Actual logins and game services are unverified.")
		}
	}
	return report{}
}

func playerCount(n int) string {
	text := fmt.Sprint(n)
	for i := len(text) - 3; i > 0; i -= 3 {
		text = text[:i] + "," + text[i:]
	}
	return text
}

func riotReport(raw []byte, id string, eu bool) report {
	type title struct{ Locale, Content string }
	type item struct {
		Titles  []title
		Stage   string `json:"maintenance_status"`
		Updates []struct{ Translations []title }
	}
	var v struct {
		ID                      string
		Incidents, Maintenances []item
	}
	expected := map[string]string{"riot": "KeystoneFoundationLive", "league": "NA1", "valorant": "NA"}
	if eu {
		expected["league"] = "EUW1"
		expected["valorant"] = "EU"
	}
	if json.Unmarshal(raw, &v) != nil || !strings.EqualFold(v.ID, expected[id]) || v.Incidents == nil || v.Maintenances == nil {
		return report{}
	}
	english := func(rows []title) string {
		for _, t := range rows {
			if t.Locale == "en_US" {
				return t.Content
			}
		}
		return ""
	}
	var notes []string
	active := len(v.Incidents) > 0
	subject := "Riot notice"
	for i, x := range append(v.Incidents, v.Maintenances...) {
		if i >= len(v.Incidents) && x.Stage == "" {
			return report{}
		}
		if x.Stage == "complete" {
			continue
		}
		if x.Stage != "" && x.Stage != "scheduled" {
			active = true
		}
		text := english(x.Titles)
		if active && len(notes) == 0 && text != "" && len(text) < 50 {
			subject = text
			text = ""
		}
		if len(x.Updates) > 0 {
			if text != "" {
				text += " · "
			}
			text += english(x.Updates[0].Translations)
		}
		notes = append(notes, text)
	}
	if active {
		return notice(subject, strings.TrimSpace(strings.Join(notes, "\n")))
	}
	if len(notes) > 0 {
		return report{state: clearFeed, summary: "Planned maintenance", details: strings.Join(notes, "\n")}
	}
	return report{state: clearFeed, summary: "No issues listed"}
}
