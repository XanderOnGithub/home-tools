package discord

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/bwmarrin/discordgo"
)

// Only the original, public conversion inputs travel with the menu.
// No mutable session, timers or writes to the shared message on selection.
func sensMenu(in invocation, now time.Time) *discordgo.SelectMenu {
	id := fmt.Sprintf("sens:%s:%d:%s:%g:%d:%d", in.userID, now.Add(15*time.Minute).Unix(), in.str("from_game"), in.num("value"), in.integer("from_dpi"), in.integer("to_dpi"))
	if len(id) > 100 {
		return nil
	}
	m := &discordgo.SelectMenu{CustomID: id, Placeholder: "Compare another game privately", MaxValues: 1}
	for _, game := range sensGames {
		if game.Slug != in.str("to_game") {
			m.Options = append(m.Options, discordgo.SelectMenuOption{Label: game.Name, Value: game.Slug})
		}
	}
	return m
}

func (b *Bot) compareSens(user, id string, values []string) reply {
	expired := reply{private: true, content: "This comparison is unavailable. Run `/sens` for a new one."}
	parts := strings.Split(id, ":")
	if len(parts) != 7 || parts[0] != "sens" || len(values) != 1 {
		return expired
	}
	if user == "" || parts[1] != user {
		return reply{private: true, content: "Run `/sens` to compare your own settings."}
	}
	until, e1 := strconv.ParseInt(parts[2], 10, 64)
	value, e2 := strconv.ParseFloat(parts[4], 64)
	from, e3 := strconv.ParseInt(parts[5], 10, 32)
	to, e4 := strconv.ParseInt(parts[6], 10, 32)
	if e1 != nil || e2 != nil || e3 != nil || e4 != nil || b.now().Unix() >= until || from > 64000 || to > 64000 {
		return expired
	}
	rep := b.sens(invocation{opts: map[string]any{"from_game": parts[3], "to_game": values[0], "value": value, "from_dpi": from, "to_dpi": to}})
	rep.private = true
	return rep
}

func (b *Bot) onSelect(s *discordgo.Session, i *discordgo.InteractionCreate) {
	u := i.User
	if i.Member != nil {
		u = i.Member.User
	}
	if u == nil {
		return
	}
	data := i.MessageComponentData()
	rep := b.compareSens(u.ID, data.CustomID, data.Values)
	r := interactionResponder{s: s, i: i.Interaction}
	if err := r.send(rep); err != nil {
		b.log.Warn("discord comparison", "err", err)
	}
}
