package discord

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/bwmarrin/discordgo"
)

func TestCommunityPrivacy(t *testing.T) {
	b, _ := newTestBot(t)
	for _, cmd := range []string{"start", "stop", "restart", "whitelist"} {
		if got := b.complete(context.Background(), invocation{command: cmd, focused: "server", userID: bob}); len(got) > 0 {
			t.Fatal(cmd, got)
		}
	}
	for _, cmd := range commands(Features{}) {
		if cmd.Name == "Quote" && (cmd.Type != discordgo.MessageApplicationCommand || cmd.Description != "") {
			t.Fatal(cmd)
		}
	}
	r := &fakeResponder{}
	if err := b.community(&discordgo.Interaction{ChannelID: channel}, invocation{command: "teams", userID: bob}, r); err != nil || !r.private || !r.deferred || len(b.store.Usage()) != 0 {
		t.Fatal(err, r)
	}
}

func TestCommunityAvatar(t *testing.T) {
	u := &discordgo.User{ID: alice, Username: "Alice", Avatar: "a_abc"}
	i := &discordgo.Interaction{Type: discordgo.InteractionApplicationCommand, User: u, Data: discordgo.ApplicationCommandInteractionData{Name: "avatar"}}
	if rep := avatarCard(i); !rep.private || !strings.Contains(rep.image, ".gif") || len(rep.rows[0].Components) != 1 {
		t.Fatal(rep)
	}
	i.GuildID = channel
	i.Data = discordgo.ApplicationCommandInteractionData{Name: "avatar", Options: []*discordgo.ApplicationCommandInteractionDataOption{{Name: "member", Type: discordgo.ApplicationCommandOptionUser, Value: bob}}, Resolved: &discordgo.ApplicationCommandInteractionDataResolved{
		Users:   map[string]*discordgo.User{bob: {ID: bob, Username: "Bob"}},
		Members: map[string]*discordgo.Member{bob: {Nick: "Bobby", Avatar: "abc"}},
	}}
	rep := avatarCard(i)
	if !rep.private || rep.title != "Bobby" || !strings.Contains(rep.image, bob) || len(rep.rows[0].Components) != 2 {
		t.Fatal(rep)
	}
}

func TestQuotePreview(t *testing.T) {
	b, _ := newTestBot(t)
	m := &discordgo.Message{ID: "444", ChannelID: channel, Author: &discordgo.User{ID: alice, Username: "Alice"}, Content: "gg @everyone"}
	i := &discordgo.Interaction{Type: discordgo.InteractionApplicationCommand, GuildID: "333", ChannelID: channel, Data: discordgo.ApplicationCommandInteractionData{Name: "Quote", TargetID: m.ID, Resolved: &discordgo.ApplicationCommandInteractionDataResolved{Messages: map[string]*discordgo.Message{m.ID: m}}}}
	d, issue := quoteDraft(i)
	if issue != "" || !d.ready() {
		t.Fatal(issue)
	}
	p := b.preview(d)
	if !p.private || p.title != "Alice" || len(p.rows) != 1 || !strings.Contains(p.content, "333/"+channel+"/444") {
		t.Fatal(p)
	}
	public := b.result(d)
	if public.private || len(public.rows) != 0 || public.message().AllowedMentions != noPings {
		t.Fatal(public)
	}
	for _, body := range []string{"", "||secret||", strings.Repeat("x", 1200)} {
		m.Content = body
		if _, issue := quoteDraft(i); issue == "" {
			t.Fatal("unsafe body")
		}
	}
	m.Content = "gg"
	m.ChannelID = "other"
	if _, issue := quoteDraft(i); issue == "" {
		t.Fatal("cross-channel")
	}
}

func TestTeamPicker(t *testing.T) {
	b, _ := newTestBot(t)
	d := draft{kind: "teams"}
	if d.ready() || d.change("players", []string{alice, alice}, nil) == "" {
		t.Fatal("invalid roster")
	}
	roster := []string{alice, bob, "12345678901234567", "12345678901234568", "12345678901234569"}
	if issue := d.change("players", roster, nil); issue != "" {
		t.Fatal(issue)
	}
	for range 5 {
		if issue := d.change("shuffle", nil, nil); issue != "" {
			t.Fatal(issue)
		}
		rep := b.result(d)
		if rep.title != "3 vs 2" || len(rep.rows) != 0 || rep.message().AllowedMentions != noPings {
			t.Fatal(rep)
		}
		for _, id := range roster {
			if strings.Count(rep.content, id) != 1 {
				t.Fatal(rep)
			}
		}
	}
	raw, err := json.Marshal(b.preview(d).message())
	if err != nil || !strings.Contains(string(raw), `"type":5`) || !strings.Contains(string(raw), `"default_values"`) {
		t.Fatal(err, string(raw))
	}
}
