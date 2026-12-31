package discord

import (
	secure "crypto/rand"
	"fmt"
	"math"
	random "math/rand/v2"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/bwmarrin/discordgo"
)

// Drafts live only in memory. Rotate the control ID after each successful
// edit so a late modal or double click can't overwrite a newer preview.
type draft struct {
	service                string
	eu                     bool
	reports                []report
	players                []string
	channel, quote, source string
	id, owner, kind        string
	expires                time.Time
	name                   string
	hex                    uint32
	animated               bool
	from, to               string
	value                  float64
	dpi, target            int
}

type editorStore struct {
	mu     sync.Mutex
	active map[string]draft
}

func (s *editorStore) put(d draft, now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.active == nil {
		s.active = make(map[string]draft)
	}
	oldest := ""
	for id, v := range s.active {
		if !v.expires.After(now) {
			delete(s.active, id)
			continue
		}
		if oldest == "" || v.expires.Before(s.active[oldest].expires) {
			oldest = id
		}
	}
	if len(s.active) >= 256 {
		delete(s.active, oldest)
	}
	if d.expires.After(now) {
		s.active[d.id] = d
	}
}

// Claim the draft for one operation. Never hold the lock over Discord I/O.
func (s *editorStore) take(id, user string, now time.Time) (draft, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, ok := s.active[id]
	if !ok || d.owner != user {
		return draft{}, false
	}
	delete(s.active, id)
	return d, d.expires.After(now)
}

func (b *Bot) openEditor(in invocation, r responder) error {
	d := draft{id: secure.Text(), owner: in.userID, kind: in.command, expires: b.now().Add(15 * time.Minute)}
	if d.kind == "blob" {
		d.name = strings.TrimSpace(in.str("name"))
		if d.name == "" {
			d.name = clip(strings.TrimSpace(in.userName), maxNameLen)
		}
		if d.name == "" {
			d.name = "Pebble"
		}
		c := Color(in.str("color"))
		if c == "" {
			c = b.Persona().Color
		}
		var ok bool
		d.hex, ok = colorHex[c]
		if !ok || utf8.RuneCountInString(d.name) > maxNameLen {
			return r.send(reply{private: true, content: "Choose a preset and a name up to 32 characters."})
		}
		d.animated, _ = in.opts["animated"].(bool)
	} else {
		d.from, d.to = in.str("from_game"), in.str("to_game")
		if d.from != "" && sensBySlug[d.from].Name == "" || d.to != "" && sensBySlug[d.to].Name == "" {
			return r.send(reply{private: true, content: "Choose a game from the list."})
		}
		d.value, d.dpi, d.target = in.num("value"), in.integer("from_dpi"), in.integer("to_dpi")
	}
	return b.startPreview(d, r)
}

func (b *Bot) startPreview(d draft, r responder) error {
	if err := r.later(true); err != nil {
		return err
	}
	if d.kind == "status" {
		b.loadServices(&d)
	}
	rep := b.preview(d)
	if err := r.edit(rep); err != nil {
		return err
	}
	b.editors.put(d, b.now())
	return nil
}

// Native emoji are visible inside mobile selects and require no external CDN.
var gameStyle = map[string]struct {
	icon  string
	color int
}{
	"apex": {"🔺", 0xe65045}, "arcraiders": {"🌈", 0xf7b548}, "battlefield6": {"🚁", 0xf8893c},
	"cod": {"🎖️", 0x96b25b}, "cs2": {"💣", 0xe8a935}, "deadlock": {"🕯️", 0x83cba4},
	"tarkov": {"🎒", 0xbda67b}, "fortnite": {"🚌", 0x7795ff}, "marvelrivals": {"⚡", 0xffda43},
	"overwatch2": {"🛡️", 0xfa9525}, "roblox": {"🧱", 0x6699ff}, "rust": {"⚙️", 0xc76447},
	"splitgate2": {"🌀", 0x52b3eb}, "tf2": {"🔧", 0xd7784b}, "thefinals": {"🏆", 0xef365c},
	"valheim": {"🪓", 0x54b89f}, "valorant": {"🎯", 0xff4655},
}

func (d draft) control(action string) string { return "edit:" + d.id + ":" + action }

func (d draft) games(action, label, slug string) discordgo.ActionsRow {
	m := discordgo.SelectMenu{CustomID: d.control(action), Placeholder: label, MaxValues: 1}
	for _, g := range sensGames {
		m.Options = append(m.Options, discordgo.SelectMenuOption{Label: strings.Split(label, " · ")[0] + " · " + g.Name, Value: g.Slug, Default: g.Slug == slug, Emoji: &discordgo.ComponentEmoji{Name: gameStyle[g.Slug].icon}})
	}
	return discordgo.ActionsRow{Components: []discordgo.MessageComponent{m}}
}

func (d draft) ready() bool {
	switch d.kind {
	case "status":
		return len(d.reports) > 0
	case "Quote":
		return d.quote != "" && d.source != ""
	case "blob":
		return true
	case "teams":
		return len(d.players) >= 2
	case "sens":
		return d.from != "" && d.to != "" && d.value > 0 && (d.target == 0 || d.dpi > 0)
	}
	return false
}

func (b *Bot) result(d draft) reply {
	if d.kind == "status" {
		return d.serviceCard()
	}
	if d.kind == "Quote" || d.kind == "teams" {
		return d.communityResult()
	}
	if d.kind == "blob" {
		return b.drawBlob(d.name, d.hex, d.animated)
	}
	if !d.ready() {
		hint := "Choose both games and enter your current sensitivity."
		if d.value > 0 {
			hint = "Current sensitivity · `" + trimFloat(d.value, 4) + "`\nChoose both games to convert."
		} else if d.from != "" && d.to != "" {
			hint = "Select **Sensitivity & DPI** to enter your current settings."
		}
		if d.target > 0 && d.dpi == 0 {
			hint = "Enter your current DPI to use a new DPI."
		}
		return reply{title: "Sensitivity", content: hint, accent: int(colorHex[b.Persona().Color])}
	}
	rep := b.sens(invocation{opts: map[string]any{"from_game": d.from, "to_game": d.to, "value": d.value, "from_dpi": int64(d.dpi), "to_dpi": int64(d.target)}})
	style := gameStyle[d.to]
	rep.detail = strings.Replace(rep.detail, "From ", "From "+gameStyle[d.from].icon+" ", 1)
	rep.title = style.icon + " " + rep.title
	rep.accent = style.color
	return rep
}

func (b *Bot) preview(d draft) reply {
	rep := b.result(d)
	rep.private = true
	button := func(action, label string, style discordgo.ButtonStyle, disabled bool) discordgo.Button {
		return discordgo.Button{CustomID: d.control(action), Label: label, Style: style, Disabled: disabled}
	}
	var actions []discordgo.MessageComponent
	if d.kind == "status" {
		actions = b.statusControls(d, &rep)
	} else if d.kind == "teams" {
		rep.rows = []discordgo.ActionsRow{d.playerMenu()}
		actions = []discordgo.MessageComponent{button("shuffle", "Reshuffle", discordgo.PrimaryButton, !d.ready())}
	} else if d.kind == "blob" {
		toggle := "Animate"
		if d.animated {
			toggle = "Make still"
		}
		actions = []discordgo.MessageComponent{button("settings", "Name & color", discordgo.PrimaryButton, false), button("animate", toggle, discordgo.SecondaryButton, false), button("random", "Randomize", discordgo.SecondaryButton, false)}
	} else if d.kind == "sens" {
		rep.rows = []discordgo.ActionsRow{d.games("from", "From · Current game", d.from), d.games("to", "To · Target game", d.to)}
		actions = []discordgo.MessageComponent{button("settings", "Sensitivity & DPI", discordgo.PrimaryButton, false), button("swap", "Swap games", discordgo.SecondaryButton, d.from == "" || d.to == "")}
	}
	if len(actions) > 0 {
		rep.rows = append(rep.rows, discordgo.ActionsRow{Components: actions})
	}
	rep.rows = append(rep.rows, discordgo.ActionsRow{Components: []discordgo.MessageComponent{
		button("share", "Share", discordgo.SuccessButton, !d.ready() || d.kind == "blob" && rep.file == nil), button("cancel", "Cancel", discordgo.SecondaryButton, false),
	}})
	if rep.detail != "" {
		rep.detail += "\n-# "
	}
	rep.detail += fmt.Sprintf("Private preview · Expires <t:%d:R>", d.expires.Unix())
	return rep
}

func (d *draft) change(action string, values []string, fields map[string]string) string {
	if d.kind == "status" {
		return d.changeService(action, values)
	}
	if d.kind == "teams" {
		return d.changeTeams(action, values)
	}
	const invalid = "That control is unavailable. Use the latest preview."
	if d.kind == "Quote" {
		return invalid
	}
	if d.kind == "blob" {
		switch action {
		case "animate":
			d.animated = !d.animated
		case "random":
			d.hex = random.Uint32() & 0xffffff
			d.name = fmt.Sprintf("%s %s", []string{"Mint", "Sunny", "Velvet", "Mango", "Cosmic", "Tiny", "Lucky", "Sleepy"}[random.IntN(8)], []string{"Bean", "Sprout", "Puff", "Momo", "Boba", "Pebble", "Wisp", "Mochi"}[random.IntN(8)])
		case "apply":
			name := strings.TrimSpace(fields["name"])
			hex, err := strconv.ParseUint(fields["color"], 10, 24)
			if err != nil || name == "" || utf8.RuneCountInString(name) > maxNameLen {
				return "Choose a color and a name of 1–32 characters."
			}
			d.name, d.hex = name, uint32(hex)
		default:
			return invalid
		}
		return ""
	}
	switch action {
	case "from", "to":
		if len(values) != 1 || sensBySlug[values[0]].Name == "" {
			return invalid
		}
		if action == "from" {
			d.from = values[0]
		} else {
			d.to = values[0]
		}
	case "swap":
		if d.from == "" || d.to == "" {
			return invalid
		}
		d.from, d.to = d.to, d.from
	case "apply":
		v, err := strconv.ParseFloat(strings.ReplaceAll(strings.TrimSpace(fields["value"]), ",", "."), 64)
		if err != nil || math.IsNaN(v) || v < 0.0001 || v > 9007199254740991 {
			return "Enter a sensitivity of at least 0.0001."
		}
		dpi := func(s string) int {
			s = strings.TrimSpace(s)
			if s == "" {
				return 0
			}
			n, e := strconv.Atoi(s)
			if e != nil || n < 1 || n > 64000 {
				return -1
			}
			return n
		}
		from, to := dpi(fields["dpi"]), dpi(fields["target"])
		if from < 0 || to < 0 || to > 0 && from == 0 {
			return "Use whole DPI values from 1 to 64000. Include current DPI when changing it."
		}
		d.value, d.dpi, d.target = v, from, to
	default:
		return invalid
	}
	return ""
}
