package discord

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf16"

	"github.com/bwmarrin/discordgo"
)

// State is always written out as well as shown by the accent.
const (
	success = 0x22c55e
	pending = 0xf59e0b
	neutral = 0x71717a
	failure = 0xef4444
)

// DiscordGo v0.29 has no type 24 yet. These disclosures are local to
// each viewer. Never put private information behind a public disclosure.
type disclosure struct {
	Label      string                       `json:"label"`
	Components []discordgo.MessageComponent `json:"components"`
}

func (d disclosure) Type() discordgo.ComponentType { return 24 }
func (d disclosure) MarshalJSON() ([]byte, error) {
	type item disclosure
	return json.Marshal(struct {
		Type  discordgo.ComponentType `json:"type"`
		Items []item                  `json:"items"`
	}{d.Type(), []item{item(d)}})
}

// Bound each slot conservatively even for supplementary Unicode characters.
func clip(s string, n int) string {
	units, cut := 0, 0
	for i, r := range s {
		if units < n {
			cut = i
		}
		units += utf16.RuneLen(r)
		if units > n {
			return s[:cut] + "…"
		}
	}
	return s
}

func (rep reply) card() discordgo.Container {
	accent := rep.accent
	if accent == 0 && rep.file == nil {
		accent = neutral
	}
	var parts []discordgo.MessageComponent
	text := func(s string) { parts = append(parts, discordgo.TextDisplay{Content: s}) }
	if rep.title != "" {
		text("### " + clip(rep.title, 120))
	}
	if rep.content != "" {
		text(clip(rep.content, 1350))
	}
	if rep.roster != "" {
		parts = append(parts, disclosure{"Playing now", []discordgo.MessageComponent{discordgo.TextDisplay{Content: clip(rep.roster, 1200)}}})
	}
	if rep.image != "" {
		parts = append(parts, discordgo.MediaGallery{Items: []discordgo.MediaGalleryItem{{Media: discordgo.UnfurledMediaItem{URL: rep.image}, Description: &rep.alt}}})
	}
	if rep.file != nil {
		media := discordgo.UnfurledMediaItem{URL: "attachment://" + rep.file.name}
		if strings.HasPrefix(rep.file.contentType, "image/") {
			parts = append(parts, discordgo.MediaGallery{Items: []discordgo.MediaGalleryItem{{Media: media, Description: &rep.alt}}})
		} else {
			parts = append(parts, discordgo.FileComponent{File: media})
		}
	}
	if rep.detail != "" {
		parts = append(parts, discordgo.Separator{})
		text("-# " + clip(rep.detail, 280))
	}
	for _, row := range rep.rows {
		parts = append(parts, row)
	}
	return discordgo.Container{AccentColor: &accent, Components: parts}
}

// Omit legacy fields entirely on creation. WebhookEdit lacks Flags and
// InteractionResponseData serializes content even when it is empty.
type cardMessage struct {
	Flags           discordgo.MessageFlags            `json:"flags"`
	Components      []discordgo.MessageComponent      `json:"components"`
	AllowedMentions *discordgo.MessageAllowedMentions `json:"allowed_mentions"`
}

func (rep reply) message() cardMessage {
	return cardMessage{discordgo.MessageFlagsIsComponentsV2, []discordgo.MessageComponent{rep.card()}, noPings}
}

// Keep DiscordGo's rate limiting and multipart support. The original
// interaction fixes visibility, so edits must not resend the ephemeral bit.
func (r *interactionResponder) write(rep reply, edit bool) error {
	msg := rep.message()
	method, url := "PATCH", discordgo.EndpointInteractionResponseActions(r.i.AppID, r.i.Token)
	var payload any = msg
	if !edit {
		method, url = "POST", discordgo.EndpointInteractionResponse(r.i.ID, r.i.Token)
		msg.Flags |= flags(rep.private)
		payload = struct {
			Type discordgo.InteractionResponseType `json:"type"`
			Data cardMessage                       `json:"data"`
		}{discordgo.InteractionResponseChannelMessageWithSource, msg}
	}
	return r.post(method, url, payload, rep.file)
}

func (r *interactionResponder) post(method, url string, payload any, f *attachment, options ...discordgo.RequestOption) error {
	if f != nil {
		kind, body, err := discordgo.MultipartBodyWithJSON(payload, []*discordgo.File{{Name: f.name, ContentType: f.contentType, Reader: bytes.NewReader(f.data)}})
		if err != nil {
			return err
		}
		_, err = r.s.RequestRaw(method, url, kind, body, url, 0, options...)
		return err
	}
	_, err := r.s.RequestWithBucketID(method, url, payload, url, options...)
	return err
}

// Keep large lists complete without filling a phone screen. The interaction
// was deferred privately, so the file has the same audience as the list.
func whitelistCard(server string, players []string) reply {
	rep := reply{title: discordEscape(server) + " · Whitelist", content: "No players yet."}
	if len(players) == 0 {
		return rep
	}
	rep.content = discordEscape(strings.Join(players, ", "))
	rep.detail = fmt.Sprintf("Players · %d", len(players))
	if len(players) > 20 || clip(rep.content, 1200) != rep.content {
		rep.content = "The full list is attached."
		rep.file = &attachment{"whitelist.txt", "text/plain", []byte(strings.Join(players, "\n"))}
	}
	return rep
}
