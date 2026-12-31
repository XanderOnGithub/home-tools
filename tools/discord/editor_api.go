package discord

import (
	secure "crypto/rand"
	"encoding/json"
	"strconv"
	"strings"

	"github.com/bwmarrin/discordgo"
)

// DiscordGo v0.29 cannot encode Labels or a Color Picker. Keep those
// wire types local to this adapter.
func (d draft) modal() map[string]any {
	type obj = map[string]any
	var rows []obj
	label := func(name string, input obj) { rows = append(rows, obj{"type": 18, "label": name, "component": input}) }
	text := func(name, id, value string, required bool, maxLen int) {
		input := obj{"type": 4, "style": 1, "custom_id": id, "required": required, "max_length": maxLen}
		if value != "" {
			input["value"] = value
		}
		label(name, input)
	}
	title := "Blob settings"
	if d.kind == "blob" {
		text("Name", "name", d.name, true, maxNameLen)
		label("Color", obj{"type": 28, "custom_id": "color", "default": d.hex, "required": true})
	} else {
		title = "Sensitivity & DPI"
		number := func(n float64) string {
			if n == 0 {
				return ""
			}
			return strconv.FormatFloat(n, 'f', -1, 64)
		}
		text("Current sensitivity", "value", number(d.value), true, 24)
		text("Current DPI", "dpi", number(float64(d.dpi)), false, 5)
		text("New DPI if changing", "target", number(float64(d.target)), false, 5)
	}
	return obj{"type": 9, "data": obj{"title": title, "custom_id": d.control("apply"), "components": rows}}
}

// The gateway emits the original event even if the typed modal decoder
// rejects type 18. Only handle our own submits here, once.
func (b *Bot) onEditorModal(s *discordgo.Session, e *discordgo.Event) {
	if e.Type != "INTERACTION_CREATE" {
		return
	}
	var m struct {
		Type      int
		ID, Token string
		AppID     string `json:"application_id"`
		User      *discordgo.User
		Member    *discordgo.Member
		Data      struct {
			ID         string `json:"custom_id"`
			Components []struct {
				Component struct {
					ID    string `json:"custom_id"`
					Value json.RawMessage
				}
			}
		}
	}
	if json.Unmarshal(e.RawData, &m) != nil || m.Type != 5 || !strings.HasPrefix(m.Data.ID, "edit:") || !strings.HasSuffix(m.Data.ID, ":apply") {
		return
	}
	u := m.User
	if m.Member != nil {
		u = m.Member.User
	}
	if u == nil {
		return
	}
	fields := map[string]string{}
	for _, row := range m.Data.Components {
		c := row.Component
		if c.ID == "color" {
			fields[c.ID] = string(c.Value)
			continue
		}
		var value string
		if json.Unmarshal(c.Value, &value) == nil {
			fields[c.ID] = value
		}
	}
	i := &discordgo.Interaction{ID: m.ID, AppID: m.AppID, Token: m.Token, Type: discordgo.InteractionModalSubmit}
	b.onEditorAction(s, i, u.ID, m.Data.ID, nil, fields)
}

func (b *Bot) onEditorAction(s *discordgo.Session, i *discordgo.Interaction, user, id string, values []string, fields map[string]string) {
	r := &interactionResponder{s: s, i: i}
	if err := b.act(r, user, id, values, fields); err != nil {
		// Request errors can include the interaction token in the URL.
		b.log.Warn("discord editor request failed", "interaction", i.ID)
	}
}

func (b *Bot) act(r *interactionResponder, user, id string, values []string, fields map[string]string) error {
	reject := func(msg string) error { return r.send(reply{private: true, content: msg}) }
	parts := strings.Split(id, ":")
	if user == "" || len(parts) != 3 || parts[0] != "edit" || (parts[2] == "apply") != (fields != nil) {
		return reject("Use the controls on the latest preview.")
	}
	d, ok := b.editors.take(parts[1], user, b.now())
	if !ok {
		return reject("This preview is busy, expired or out of date. Use the latest controls or run the command again.")
	}
	if d.kind == "blob" && !b.store.Config().Features.Blob.Enabled {
		return reject("Blob creation is currently off.")
	}
	original := d
	restore := true
	defer func() {
		if restore {
			b.editors.put(original, b.now())
		}
	}()
	action := parts[2]
	switch action {
	case "settings":
		if d.kind != "blob" && d.kind != "sens" {
			return reject("Use the latest preview.")
		}
		url := discordgo.EndpointInteractionResponse(r.i.ID, r.i.Token)
		return r.post("POST", url, d.modal(), nil)
	case "share":
		if d.channel != "" && d.channel != r.i.ChannelID {
			return reject("Share from the original channel.")
		}
		if !d.ready() {
			return reject("Finish your settings before sharing.")
		}
	case "cancel":
	default:
		if issue := d.change(action, values, fields); issue != "" {
			return reject(issue)
		}
	}
	// Acknowledge the component before rendering the PNG or GIF.
	url := discordgo.EndpointInteractionResponse(r.i.ID, r.i.Token)
	if err := r.post("POST", url, map[string]int{"type": 6}, nil); err != nil {
		return err
	}
	switch action {
	case "cancel":
		restore = false
		return r.replace(reply{content: "Preview discarded."})
	case "share":
		result := b.result(d)
		if result.private {
			return r.replace(b.preview(d))
		}
		// Never replay an ambiguous send after a timeout.
		restore = false
		target := discordgo.EndpointFollowupMessage(r.i.AppID, r.i.Token)
		if err := r.post("POST", target, result.message(), result.file, discordgo.WithRestRetries(0)); err != nil {
			_ = r.replace(reply{content: "Couldn’t confirm sharing. Check the channel before trying again.", accent: failure})
			return err
		}
		return r.replace(reply{content: "Shared in this conversation.", accent: success})
	default:
		if d.kind == "status" {
			if action == "watch" || action == "unwatch" {
				p, _ := lookupProvider(d.service)
				b.monitor.watch(subscription{p.key(d.eu), user}, action, b.now())
			}
			b.loadServices(&d)
		}
		d.id = secure.Text()
		if err := r.replace(b.preview(d)); err != nil {
			return err
		}
		restore = false
		b.editors.put(d, b.now())
		return nil
	}
}

// PATCH replaces the previous attachment instead of accumulating old renders.
func (r *interactionResponder) replace(rep reply) error {
	files := []map[string]any{}
	if rep.file != nil {
		files = append(files, map[string]any{"id": 0, "filename": rep.file.name})
	}
	payload := struct {
		cardMessage
		Attachments []map[string]any `json:"attachments"`
	}{rep.message(), files}
	return r.post("PATCH", discordgo.EndpointInteractionResponseActions(r.i.AppID, r.i.Token), payload, rep.file)
}
