package discord

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"strings"
	"time"

	"github.com/bwmarrin/discordgo"
)

// Status boards (decision #42): each configured (server, channel) pair is
// one message the bot keeps editing, so the channel never fills up. The
// message ID is remembered in state.json, so a restart of Home Tools
// keeps editing the same message.
//
// Every boardInterval the bot asks the games tool once (one request for
// all servers), renders each board, and edits only the ones whose content
// changed: a hash per board (O(1) compare) instead of an edit per tick,
// which keeps it far below Discord's rate limits. Uptime needs no edits:
// it's a Discord timestamp (<t:…:R>), which every viewer's app counts up.

const boardInterval = 30 * time.Second

// boardKey identifies a board in state.json.
func boardKey(b StatusBoard) string { return b.ServerID + ":" + b.ChannelID }

// runBoards syncs the boards every boardInterval and when woken.
func (b *Bot) runBoards(ctx context.Context) {
	sent := make(map[string]uint64)  // board key → hash of what's showing
	failing := make(map[string]bool) // boards whose last update failed, so it's logged once
	t := time.NewTicker(boardInterval)
	defer t.Stop()
	for {
		b.syncBoards(ctx, sent, failing)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		case <-b.boardsWake:
		}
	}
}

// syncBoards brings every board up to date and removes the messages of
// boards that were taken out of the config.
func (b *Bot) syncBoards(ctx context.Context, sent map[string]uint64, failing map[string]bool) {
	cfg := b.store.Config()
	byID := map[string]GameServer{}
	list, listErr := b.gameServers(ctx, 0) // always fresh: this is the once-per-tick fetch
	for _, s := range list {
		byID[s.ID] = s
	}
	if listErr != nil {
		b.log.Debug("discord boards: games list", "err", listErr)
	}

	keep := make(map[string]bool, len(cfg.StatusBoards))
	for _, board := range cfg.StatusBoards {
		key := boardKey(board)
		keep[key] = true
		srv, found := byID[board.ServerID]
		e := boardCard(board.ServerID, srv, found, listErr)
		h := hashCard(e)
		if sent[key] == h {
			continue
		}
		e.detail = fmt.Sprintf("Last change <t:%d:R> · Updates automatically", b.now().Unix())
		if err := b.putBoard(board, e); err != nil {
			if !failing[key] {
				b.log.Warn("discord status board", "server", board.ServerID, "channel", board.ChannelID, "err", err)
			}
			failing[key] = true
			continue
		}
		delete(failing, key)
		sent[key] = h
	}

	for key, msgID := range b.store.StatusMessages() {
		if keep[key] {
			continue
		}
		_, channel, _ := strings.Cut(key, ":")
		if err := b.sess.ChannelMessageDelete(channel, msgID); err != nil && !isUnknown(err) {
			b.log.Warn("discord delete status board", "key", key, "err", err)
			continue // try again next tick
		}
		if err := b.store.SetStatusMessage(key, ""); err != nil {
			b.log.Error("discord status board state", "err", err)
		}
		delete(sent, key)
		delete(failing, key)
	}
}

// putBoard edits the board's message, or posts a new one when there's
// none yet or it was deleted in Discord.
func (b *Bot) putBoard(board StatusBoard, e reply) error {
	key := boardKey(board)
	url := discordgo.EndpointChannelMessages(board.ChannelID)
	if id := b.store.StatusMessage(key); id != "" {
		// Clear the old embed in the same edit that switches the message to V2.
		patch := struct {
			cardMessage
			Embeds []any `json:"embeds"`
		}{e.message(), []any{}}
		_, err := b.sess.RequestWithBucketID("PATCH", discordgo.EndpointChannelMessage(board.ChannelID, id), patch, url+"/:id")
		if !isUnknown(err) {
			return err
		}
	}
	// Only decode the ID. DiscordGo cannot decode a returned Collapsible.
	data, err := b.sess.RequestWithBucketID("POST", url, e.message(), url)
	if err != nil {
		return err
	}
	var m struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(data, &m); err != nil {
		return err
	}
	if m.ID == "" {
		return errors.New("missing board message ID")
	}
	return b.store.SetStatusMessage(key, m.ID)
}

// isUnknown reports whether Discord said the message is gone.
func isUnknown(err error) bool {
	var rest *discordgo.RESTError
	return errors.As(err, &rest) && rest.Message != nil && rest.Message.Code == discordgo.ErrCodeUnknownMessage
}

// boardCard renders one server. Only the count stays visible on a busy board.
func boardCard(id string, s GameServer, found bool, listErr error) reply {
	title := discordEscape(s.Name)
	switch {
	case listErr != nil:
		return reply{title: discordEscape(id), accent: failure, content: "**Status unknown** · I can't reach the game servers right now."}
	case !found:
		return reply{title: discordEscape(id), accent: failure, content: "**Server removed** · Check the board settings in Home Tools."}
	case s.Busy != "":
		state := powerWords[s.Busy][1]
		if state == "" {
			state = "Working"
		}
		return reply{title: title, accent: pending, content: "**" + state + "…**"}
	case s.State == nil:
		return reply{title: title, accent: failure, content: "**Unavailable** " + discordEscape(s.Error)}
	case !s.State.Running:
		return reply{title: title, accent: neutral, content: "**Stopped**"}
	}
	e := reply{title: title, accent: success, content: "**Running**"}
	if !s.State.StartedAt.IsZero() {
		e.content += fmt.Sprintf(" · started <t:%d:R>", s.State.StartedAt.Unix())
	}
	switch {
	case s.Players != nil:
		p := s.Players
		switch {
		case p.Online == 0:
			e.content += "\nNobody online"
		case p.Max > 0:
			e.content += fmt.Sprintf("\n%d of %d online", p.Online, p.Max)
		default:
			e.content += fmt.Sprintf("\n%d online", p.Online)
		}
		if p.Online > 0 {
			e.roster = discordEscape(strings.Join(p.Names, ", "))
		}
	case s.PlayersError != "":
		e.content += "\nPlayer count unavailable"
	}
	return e
}

// discordEscape stops names like "__init__" from turning into formatting.
func discordEscape(s string) string {
	return strings.NewReplacer(`\`, `\\`, "*", `\*`, "_", `\_`, "~", `\~`, "`", "\\`", "|", `\|`, ">", `\>`, "<", `\<`, "[", `\[`, "]", `\]`, "\n", " ", "\r", " ").Replace(s)
}

// Hash only visible data, before adding the changing timestamp.
func hashCard(e reply) uint64 {
	data, _ := json.Marshal(e.card())
	h := fnv.New64a()
	h.Write(data)
	return h.Sum64()
}
