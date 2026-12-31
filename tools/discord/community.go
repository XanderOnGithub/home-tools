package discord

import (
	secure "crypto/rand"
	"fmt"
	random "math/rand/v2"
	"slices"
	"strings"
	"time"

	"github.com/bwmarrin/discordgo"
)

// Use only Discord's resolved interaction data. No member roster, home
// server list, message history or elevated gateway intents are needed.
func avatarCard(i *discordgo.Interaction) reply {
	data := i.ApplicationCommandData()
	u, m := i.User, i.Member
	if m != nil {
		u = m.User
	}
	if opt := data.GetOption("member"); opt != nil {
		u, m = nil, nil
		if data.Resolved != nil {
			id, _ := opt.Value.(string)
			u, m = data.Resolved.Users[id], data.Resolved.Members[id]
		}
	}
	if u == nil {
		return reply{private: true, content: "That profile picture is unavailable."}
	}
	name := u.DisplayName()
	global := u.AvatarURL("1024")
	image := global
	links := []discordgo.MessageComponent{}
	link := func(label, url string) {
		links = append(links, discordgo.Button{Style: discordgo.LinkButton, Label: label, URL: url})
	}
	if m != nil && m.Avatar != "" && i.GuildID != "" {
		member := *m
		member.User, member.GuildID = u, i.GuildID
		image = member.AvatarURL("1024")
		name = member.DisplayName()
		link("Server avatar", image)
	}
	link("Profile avatar", global)
	return reply{title: discordEscape(name), private: true, image: image, alt: name + "'s avatar", rows: []discordgo.ActionsRow{{Components: links}}}
}

// A quote can only originate from the selected message in this channel.
// Keep attribution and a source link. No free-form author or text fields.
func quoteDraft(i *discordgo.Interaction) (draft, string) {
	data := i.ApplicationCommandData()
	if i.GuildID == "" || data.Resolved == nil {
		return draft{}, "Choose a message in this server."
	}
	m := data.Resolved.Messages[data.TargetID]
	if m == nil || m.ID != data.TargetID || m.ChannelID != i.ChannelID || m.Author == nil || m.WebhookID != "" || m.Flags&discordgo.MessageFlagsEphemeral != 0 {
		return draft{}, "Choose a regular message in this channel."
	}
	body := strings.TrimSpace(m.Content)
	if body == "" || strings.Contains(body, "||") {
		return draft{}, "Choose a text message without spoilers."
	}
	body = discordEscape(body)
	if clip(body, 1100) != body {
		return draft{}, "Choose a shorter message so the whole quote fits."
	}
	link := fmt.Sprintf("https://discord.com/channels/%s/%s/%s", i.GuildID, i.ChannelID, m.ID)
	return draft{kind: "Quote", channel: i.ChannelID, name: discordEscape(m.Author.DisplayName()), quote: body, source: link}, ""
}

func (d draft) communityResult() reply {
	if d.kind == "Quote" {
		return reply{title: d.name, content: "> " + d.quote + "\n\n[Original message](" + d.source + ")", accent: 0x9dae7c}
	}
	if len(d.players) < 2 {
		return reply{title: "Pick teams", content: "Choose 2–20 players, including yourself if you’re playing. Shuffle until you like the split.", detail: "Random teams · No pings"}
	}
	group := func(ids []string) string {
		labels := make([]string, len(ids))
		for j, id := range ids {
			labels[j] = "<@" + id + ">"
		}
		return strings.Join(labels, " · ")
	}
	mid := (len(d.players) + 1) / 2
	return reply{title: fmt.Sprintf("%d vs %d", mid, len(d.players)-mid), accent: 0x699fea,
		content: "**Team A**\n" + group(d.players[:mid]) + "\n\n**Team B**\n" + group(d.players[mid:]), detail: "Random teams · No pings"}
}

func (d *draft) changeTeams(action string, values []string) string {
	switch action {
	case "players":
		if len(values) < 2 || len(values) > 20 {
			return "Choose 2–20 players."
		}
		for j, id := range values {
			if !snowflake.MatchString(id) || slices.Contains(values[:j], id) {
				return "Choose distinct players."
			}
		}
		d.players = slices.Clone(values)
	case "shuffle":
		if len(d.players) < 2 {
			return "Choose players first."
		}
		d.players = slices.Clone(d.players)
	default:
		return "Use the latest team picker."
	}
	random.Shuffle(len(d.players), func(a, b int) { d.players[a], d.players[b] = d.players[b], d.players[a] })
	return ""
}

func (d draft) playerMenu() discordgo.ActionsRow {
	minPlayers := 2
	menu := discordgo.SelectMenu{MenuType: discordgo.UserSelectMenu, CustomID: d.control("players"), Placeholder: "Choose players", MinValues: &minPlayers, MaxValues: 20}
	for _, id := range d.players {
		menu.DefaultValues = append(menu.DefaultValues, discordgo.SelectMenuDefaultValue{ID: id, Type: discordgo.SelectMenuDefaultValueUser})
	}
	return discordgo.ActionsRow{Components: []discordgo.MessageComponent{menu}}
}

// No household usage history for community selections or message text.
func (b *Bot) community(i *discordgo.Interaction, in invocation, r responder) error {
	if in.command == "avatar" {
		return r.send(avatarCard(i))
	}
	d := draft{kind: in.command, channel: i.ChannelID}
	if in.command == "status" {
		d.service = in.str("game")
		if d.service == "" {
			d.service = "all"
		}
		if _, ok := lookupProvider(d.service); !ok && d.service != "all" {
			return r.send(reply{private: true, content: "Select a game or platform from the list."})
		}
		d.eu = in.str("region") == "eu"
	}
	if in.command == "Quote" {
		var problem string
		d, problem = quoteDraft(i)
		if problem != "" {
			return r.send(reply{private: true, content: problem})
		}
	}
	d.id, d.owner, d.expires = secure.Text(), in.userID, b.now().Add(15*time.Minute)
	return b.startPreview(d, r)
}
