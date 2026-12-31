package discord

import (
	"fmt"
	"strings"

	"github.com/bwmarrin/discordgo"
)

func serviceCommand(contexts *[]discordgo.InteractionContextType) *discordgo.ApplicationCommand {
	choices := []*discordgo.ApplicationCommandOptionChoice{}
	for _, p := range providers {
		choices = append(choices, &discordgo.ApplicationCommandOptionChoice{Name: p.name, Value: p.id})
	}
	return &discordgo.ApplicationCommand{Name: "status", Description: "Check game and platform incidents or player activity privately", Contexts: contexts, Options: []*discordgo.ApplicationCommandOption{
		{Type: discordgo.ApplicationCommandOptionString, Name: "game", Description: "Game or platform, or leave blank for all", Choices: choices},
		{Type: discordgo.ApplicationCommandOptionString, Name: "region", Description: "Regional feeds only", Choices: []*discordgo.ApplicationCommandOptionChoice{{Name: "North America", Value: "na"}, {Name: "Europe West", Value: "eu"}}},
	}}
}

func (p provider) scope(eu bool) string {
	switch p.id {
	case "xbox", "psn":
		if eu {
			return "UK"
		}
		return "US"
	case "league", "valorant":
		if eu {
			return "Europe West"
		}
		return "North America"
	case "nintendo":
		return "US feed"
	default:
		return "Global"
	}
}

func (r report) label() string {
	switch r.state {
	case clearFeed:
		if r.summary == "Planned maintenance" {
			return "🗓️ " + r.summary
		}
		return "🟢 " + r.summary
	case alert:
		return "🟠 " + clip(discordEscape(r.summary), 44)
	case signalOnly:
		return "🔹 " + r.summary
	default:
		return "⚪ Unknown"
	}
}

func (d draft) serviceCard() reply {
	if len(d.reports) == 0 {
		return reply{private: true, content: "Run `/status` to check again."}
	}
	r := d.reports[0]
	if p, ok := lookupProvider(d.service); ok {
		rep := reply{title: p.name + " · " + p.scope(d.eu), content: r.label(), accent: neutral}
		switch r.state {
		case alert:
			rep.accent = pending
		case clearFeed:
			rep.accent = success
		case unknown:
			rep.content += "\nNo usable response from the source. This does not confirm an outage."
		case signalOnly:
			rep.accent = 0x6699ef
		}
		if r.details != "" {
			for _, line := range strings.Split(clip(r.details, 750), "\n") {
				rep.content += "\n" + discordEscape(line)
			}
		}
		link := p.link
		if p.id == "xbox" && d.eu {
			link = "https://support.xbox.com/en-GB/xbox-live-status"
		}
		if p.id == "league" || p.id == "valorant" {
			region := "na"
			if d.eu {
				region = "eu"
			}
			if p.id == "league" {
				if d.eu {
					region = "euw1"
				} else {
					region = "na1"
				}
			}
			link += "?region=" + region + "&locale=en_US"
		}
		rep.content = clip(rep.content, 1100) + "\n\n[More information](<" + link + ">)"
		rep.detail = fmt.Sprintf("Checked <t:%d:R> · 60 s cache", r.at.Unix())
		if p.id == "nintendo" {
			rep.content += "\n-# Includes maintenance notices."
		}
		return rep
	}
	var body strings.Builder
	oldest := r.at
	attention := false
	for j, v := range d.reports {
		if v.at.Before(oldest) {
			oldest = v.at
		}
		if v.state == alert {
			attention = true
		}
		if j == 0 {
			body.WriteString("**Platforms**\n")
		} else if providers[j].id == "league" {
			body.WriteString("\n**Games**\n")
		}
		fmt.Fprintf(&body, "%s · %s\n", providers[j].name, v.label())
	}
	region := "North America"
	if d.eu {
		region = "Europe West"
	}
	accent := neutral
	if attention {
		accent = pending
	}
	return reply{title: "Service status · " + region, content: body.String(), accent: accent, detail: fmt.Sprintf("🔹 Partial data only · ⚪ No data\n-# Oldest check <t:%d:R> · US / UK for consoles · Nintendo US", oldest.Unix())}
}

func (d *draft) changeService(action string, values []string) string {
	switch action {
	case "service":
		if len(values) == 1 {
			if _, ok := lookupProvider(values[0]); ok || values[0] == "all" {
				d.service = values[0]
				return ""
			}
		}
	case "region":
		d.eu = !d.eu
		return ""
	case "refresh":
		return ""
	case "watch", "unwatch":
		if _, ok := lookupProvider(d.service); ok && len(d.reports) == 1 && (action == "unwatch" || d.reports[0].state == alert) {
			return ""
		}
	}
	return "Choose a service from your latest status preview."
}

func (b *Bot) statusControls(d draft, rep *reply) []discordgo.MessageComponent {
	menu := discordgo.SelectMenu{CustomID: d.control("service"), Placeholder: "Select a game or platform", MaxValues: 1}
	menu.Options = []discordgo.SelectMenuOption{{Label: "All services", Value: "all", Default: d.service == "all"}}
	for _, p := range providers {
		menu.Options = append(menu.Options, discordgo.SelectMenuOption{Label: p.name, Value: p.id, Default: d.service == p.id})
	}
	rep.rows = []discordgo.ActionsRow{{Components: []discordgo.MessageComponent{menu}}}
	button := func(action, label string) discordgo.Button {
		return discordgo.Button{Label: label, CustomID: d.control(action), Style: discordgo.SecondaryButton}
	}
	actions := []discordgo.MessageComponent{button("refresh", "Refresh")}
	p, selected := lookupProvider(d.service)
	if !selected || p.eu != "" {
		label := "Switch to EU"
		if d.eu {
			label = "Switch to NA"
		}
		actions = append(actions, button("region", label))
	}
	if selected && len(d.reports) == 1 {
		if b.monitor.watch(subscription{p.key(d.eu), d.owner}, "", b.now()) {
			rep.detail += "\n-# Recovery DM on · up to 6 hours"
			actions = append(actions, button("unwatch", "Stop alerts"))
		} else if d.reports[0].state == alert {
			actions = append(actions, button("watch", "DM when clear"))
		}
	}
	return actions
}
