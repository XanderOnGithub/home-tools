package discord

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/bwmarrin/discordgo"
)

// Slash commands (decision #42). The logic works on plain values
// (invocation in, reply out, through a responder), so it's tested without
// Discord; discordgo only appears at the edges (definitions, adapters).

// commands are the slash commands as Discord shows them: the core ones,
// plus those of the features that are on.
func commands(f Features) []*discordgo.ApplicationCommand {
	gamesChoices := make([]*discordgo.ApplicationCommandOptionChoice, len(sensGames))
	for i, g := range sensGames {
		gamesChoices[i] = &discordgo.ApplicationCommandOptionChoice{Name: g.Name, Value: g.Slug}
	}
	minSens, minDPI := 0.0001, 1.0
	everywhere := &[]discordgo.InteractionContextType{discordgo.InteractionContextGuild, discordgo.InteractionContextBotDM}
	guildOnly := &[]discordgo.InteractionContextType{discordgo.InteractionContextGuild}
	server := func(desc string) *discordgo.ApplicationCommandOption {
		return &discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionString, Name: "server", Description: desc, Required: true, Autocomplete: true}
	}
	player := &discordgo.ApplicationCommandOption{
		Type: discordgo.ApplicationCommandOptionString, Name: "player", Required: true, MaxLength: 100,
		Description: "Minecraft: their username. Valheim: their SteamID64 or Steam profile link.",
	}
	cmds := []*discordgo.ApplicationCommand{
		{
			Name: "sens", Description: "Convert your mouse sensitivity from one game to another", Contexts: everywhere,
			Options: []*discordgo.ApplicationCommandOption{
				{Type: discordgo.ApplicationCommandOptionString, Name: "from_game", Description: "The game you're used to", Required: true, Choices: gamesChoices},
				{Type: discordgo.ApplicationCommandOptionNumber, Name: "value", Description: "Your sensitivity there", Required: true, MinValue: &minSens},
				{Type: discordgo.ApplicationCommandOptionString, Name: "to_game", Description: "The game to convert to", Required: true, Choices: gamesChoices},
				{Type: discordgo.ApplicationCommandOptionInteger, Name: "from_dpi", Description: "Your mouse DPI now (optional)", MinValue: &minDPI, MaxValue: 64000},
				{Type: discordgo.ApplicationCommandOptionInteger, Name: "to_dpi", Description: "Your mouse DPI in the new game, if it changes (optional)", MinValue: &minDPI, MaxValue: 64000},
			},
		},
		{
			Name: "start", Description: "Start a game server (verified people only)", Contexts: guildOnly,
			Options: []*discordgo.ApplicationCommandOption{server("The server to start")},
		},
		{
			Name: "stop", Description: "Stop a game server (verified people only)", Contexts: guildOnly,
			Options: []*discordgo.ApplicationCommandOption{server("The server to stop")},
		},
		{
			Name: "restart", Description: "Restart a game server (verified people only)", Contexts: guildOnly,
			Options: []*discordgo.ApplicationCommandOption{server("The server to restart")},
		},
		{
			Name: "whitelist", Description: "Let players into a game server (verified people only)", Contexts: guildOnly,
			Options: []*discordgo.ApplicationCommandOption{
				{Type: discordgo.ApplicationCommandOptionSubCommand, Name: "add", Description: "Let a player in", Options: []*discordgo.ApplicationCommandOption{server("The server"), player}},
				{Type: discordgo.ApplicationCommandOptionSubCommand, Name: "remove", Description: "Take a player off the list", Options: []*discordgo.ApplicationCommandOption{server("The server"), player}},
				{Type: discordgo.ApplicationCommandOptionSubCommand, Name: "list", Description: "Who's on the list", Options: []*discordgo.ApplicationCommandOption{server("The server")}},
			},
		},
	}
	if f.Blob.Enabled {
		colors := make([]*discordgo.ApplicationCommandOptionChoice, len(AllColors))
		for i, c := range AllColors {
			colors[i] = &discordgo.ApplicationCommandOptionChoice{Name: colorNames[c], Value: string(c)}
		}
		cmds = append(cmds, &discordgo.ApplicationCommand{
			Name: "blob", Description: "Make a blob of your own: same name, same blob, every time", Contexts: everywhere,
			Options: []*discordgo.ApplicationCommandOption{
				{Type: discordgo.ApplicationCommandOptionString, Name: "name", Description: "Its name: shapes the blob and its face", Required: true, MaxLength: maxNameLen},
				{Type: discordgo.ApplicationCommandOptionString, Name: "color", Description: "Its color", Required: true, Choices: colors},
				{Type: discordgo.ApplicationCommandOptionBoolean, Name: "animated", Description: "A blinking GIF instead of a still PNG"},
			},
		})
	}
	return cmds
}

// colorNames are the colors as people read them.
var colorNames = map[Color]string{ColorGreen: "Green", ColorBlue: "Blue", ColorOrange: "Orange", ColorPurple: "Purple"}

// invocation is one use of a command, as plain values.
type invocation struct {
	command  string         // sens, restart, whitelist
	sub      string         // whitelist's add, remove, list
	opts     map[string]any // string, float64 (numbers) or int64 (integers)
	focused  string         // autocomplete: the option being typed
	userID   string
	userName string
}

// describe is the command as typed, for the usage record:
// "/whitelist add server:Survival player:Steve". /sens and /blob keep
// only their name: their options say nothing about who did what.
func (in invocation) describe() string {
	out := "/" + in.command
	if in.sub != "" {
		out += " " + in.sub
	}
	for _, k := range []string{"server", "player"} {
		if v := in.str(k); v != "" {
			out += " " + k + ":" + v
		}
	}
	return out
}

func (in invocation) str(name string) string { s, _ := in.opts[name].(string); return s }

func (in invocation) num(name string) float64 { f, _ := in.opts[name].(float64); return f }

func (in invocation) integer(name string) int { i, _ := in.opts[name].(int64); return int(i) }

// reply is a message the bot answers with.
type reply struct {
	content                    string
	title, detail, roster, alt string
	accent                     int
	menu                       *discordgo.SelectMenu
	file                       *attachment
	private                    bool // only the person who asked sees it (ephemeral)
}

// attachment is a file sent with a reply.
type attachment struct {
	name, contentType string
	data              []byte
}

// responder answers one interaction. Discord wants an answer within 3 s;
// slow work answers with later() first, then edit() within 15 min.
type responder interface {
	send(reply) error         // the answer
	later(private bool) error // "thinking…"
	edit(reply) error         // replace the answer (after send or later)
}

// handle runs a command.
func (b *Bot) handle(ctx context.Context, in invocation, r responder) error {
	if err := b.store.AddUse(CommandUse{At: b.now(), UserID: in.userID, Name: in.userName, Command: in.describe()}); err != nil {
		b.log.Warn("discord record use", "err", err) // never stops the command
	}
	switch in.command {
	case "sens":
		rep := b.sens(in)
		if !rep.private {
			rep.menu = sensMenu(in, b.now())
		}
		return r.send(rep)
	case "start", "stop", "restart":
		return b.power(ctx, in, r)
	case "whitelist":
		return b.whitelist(ctx, in, r)
	case "blob":
		if !b.store.Config().Features.Blob.Enabled { // switched off since Discord last synced
			break
		}
		return r.send(b.blob(in))
	}
	return r.send(reply{content: "I don't know that command (anymore).", private: true})
}

// sens answers /sens.
func (b *Bot) sens(in invocation) reply {
	res, err := convertSens(in.str("from_game"), in.str("to_game"), in.num("value"), in.integer("from_dpi"), in.integer("to_dpi"))
	if err != nil {
		return reply{content: "Can't convert that: " + err.Error() + ".", private: true}
	}
	dpi, to := in.integer("from_dpi"), in.integer("to_dpi")
	rep := reply{
		title:   res.To.Name + " sensitivity",
		accent:  int(colorHex[b.Persona().Color]),
		content: fmt.Sprintf("**`%s`**", trimFloat(res.Sens, 3)),
		detail:  fmt.Sprintf("From %s · %s", res.From.Name, trimFloat(in.num("value"), 4)),
	}
	if dpi > 0 {
		rep.detail += fmt.Sprintf(" · %d", dpi)
		if to > 0 && dpi != to {
			rep.detail += fmt.Sprintf(" → %d", to)
		}
		rep.detail += fmt.Sprintf(" DPI · %.1f cm/360°", res.CM360)
	}
	return rep
}

// Sizes for /blob: a PNG big enough for a profile picture; the GIF
// smaller, since every frame counts toward its size.
const (
	blobPNGPx = 512
	blobGIFPx = 256
)

// blob answers /blob with the blob for a name, as a file anyone can save.
func (b *Bot) blob(in invocation) reply {
	name := strings.TrimSpace(in.str("name"))
	c := Color(in.str("color"))
	if _, ok := colorHex[c]; !ok || name == "" || utf8.RuneCountInString(name) > maxNameLen {
		return reply{private: true, content: fmt.Sprintf("Pick a color and a name of 1–%d characters.", maxNameLen)}
	}
	animated, _ := in.opts["animated"].(bool)
	var f attachment
	var err error
	if animated {
		f.name, f.contentType = fileName(name)+".gif", "image/gif"
		f.data, err = BlobGIF(name, c, blobGIFPx)
	} else {
		f.name, f.contentType = fileName(name)+".png", "image/png"
		f.data, err = BlobPNG(name, c, blobPNGPx)
	}
	if err != nil {
		b.log.Error("discord blob", "err", err)
		return reply{private: true, content: "Couldn't draw that one, sorry."}
	}
	if strings.IndexFunc(f.name, func(r rune) bool { return r > unicode.MaxASCII }) >= 0 {
		f.name = "blob" + f.name[strings.LastIndexByte(f.name, '.'):]
	}
	return reply{title: discordEscape(name), accent: int(colorHex[c]), alt: colorNames[c] + " blob named " + name, detail: colorNames[c] + " · " + f.name, file: &f}
}

// fileName makes name safe as a file name: letters and digits kept,
// anything else becomes "-".
func fileName(name string) string {
	out := strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return '-'
	}, name)
	if strings.Trim(out, "-") == "" {
		return "blob"
	}
	return out
}

// trimFloat formats f with at most places decimals, no trailing zeros.
func trimFloat(f float64, places int) string {
	s := strings.TrimRight(fmt.Sprintf("%.*f", places, f), "0")
	return strings.TrimSuffix(s, ".")
}

// verified checks in's user and, when they aren't verified, answers for
// them and remembers the request for the settings page.
func (b *Bot) verified(in invocation, r responder) (bool, error) {
	if b.store.IsVerified(in.userID) {
		return true, nil
	}
	if err := b.store.AddRequest(AccessRequest{UserID: in.userID, Name: in.userName, Command: in.command, At: b.now()}); err != nil {
		b.log.Error("discord access request", "err", err)
		return false, r.send(reply{private: true, accent: failure, title: "Access request failed", content: "Only verified people can do that. Ask the server owner to add you in Home Tools."})
	}
	b.log.Info("discord not verified", "user", in.userName, "command", in.command)
	return false, r.send(reply{private: true, title: "Access requested", accent: pending, content: "Only verified people can do that. The server owner can approve you in Home Tools → Discord → People."})
}

// pickServer finds the server the person chose (autocomplete fills in
// IDs, but people can also type anything), answering for them if it's
// not there or can't do what's asked.
func (b *Bot) pickServer(ctx context.Context, in invocation, r responder, needWhitelist bool) (GameServer, bool, error) {
	lookup, cancel := context.WithTimeout(ctx, 1800*time.Millisecond)
	defer cancel()
	list, err := b.gameServers(lookup, 5*time.Second)
	if err != nil {
		b.log.Warn("discord games list", "err", err)
		return GameServer{}, false, r.send(reply{private: true, content: "I can't reach the game servers right now. Try again in a bit."})
	}
	want := in.str("server")
	i := slices.IndexFunc(list, func(s GameServer) bool { return s.ID == want || strings.EqualFold(s.Name, want) })
	if i < 0 {
		return GameServer{}, false, r.send(reply{private: true, content: fmt.Sprintf("There's no server called “%s”. Pick one from the list as you type.", discordEscape(want))})
	}
	srv := list[i]
	if needWhitelist && !srv.Whitelist {
		return GameServer{}, false, r.send(reply{private: true, content: discordEscape(srv.Name) + " has no whitelist set up in Home Tools."})
	}
	return srv, true, nil
}

// powerWords: the verb, while it runs, and done.
var powerWords = map[string][3]string{
	"start":   {"start", "Starting", "started"},
	"stop":    {"stop", "Stopping", "stopped"},
	"restart": {"restart", "Restarting", "restarted"},
}

// power answers /start, /stop and /restart: verified only, one at a time,
// not twice in a row on the same server (one cooldown for all three),
// and the whole channel sees it happen.
func (b *Bot) power(ctx context.Context, in invocation, r responder) error {
	if ok, err := b.verified(in, r); !ok {
		return err
	}
	srv, ok, err := b.pickServer(ctx, in, r, false)
	if !ok {
		return err
	}
	words := powerWords[in.command]
	switch {
	case srv.Busy != "":
		return r.send(reply{private: true, content: fmt.Sprintf("%s is already busy (%s). Give it a minute.", discordEscape(srv.Name), discordEscape(srv.Busy))})
	case in.command == "start" && srv.State != nil && srv.State.Running:
		return r.send(reply{private: true, content: discordEscape(srv.Name) + " is already running."})
	case in.command != "start" && srv.State != nil && !srv.State.Running:
		return r.send(reply{private: true, content: discordEscape(srv.Name) + " isn't running. Use `/start`."})
	}
	claimed := b.now()
	if wait, ok := b.cooldowns.begin(srv.ID, claimed); !ok {
		return r.send(reply{private: true, content: fmt.Sprintf("%s was started, stopped or restarted moments ago. Try again in %s.", discordEscape(srv.Name), roundUp(wait))})
	}
	title := discordEscape(srv.Name)
	by := "Requested by " + discordEscape(in.userName)
	note := ""
	if in.command != "start" {
		note = " Saving can take a minute."
	}
	if err := r.send(reply{title: title, accent: pending, content: words[1] + "…" + note, detail: by}); err != nil {
		b.cooldowns.abandon(srv.ID, claimed)
		return err
	}
	b.log.Info("discord "+in.command, "server", srv.ID, "user", in.userName, "user_id", in.userID)

	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	err = b.games.Power(ctx, srv.ID, in.command)
	wake(b.boardsWake) // the status boards show the new state
	var ge *GamesError
	switch {
	case err == nil:
		return r.edit(reply{title: title, accent: success, content: sentence(words[2]), detail: by})
	case errors.As(err, &ge) && ge.Status == http.StatusConflict:
		return r.edit(reply{title: title, accent: pending, content: discordEscape(ge.Message), detail: by})
	case errors.As(err, &ge):
		return r.edit(reply{title: title, accent: failure, content: fmt.Sprintf("Couldn't %s. %s", words[0], discordEscape(ge.Message)), detail: by})
	default:
		b.log.Error("discord "+in.command, "server", srv.ID, "err", err)
		return r.edit(reply{title: title, accent: failure, content: "I lost touch with the game servers. Check the status board before retrying.", detail: by})
	}
}

// roundUp words a wait for people: "1 min", "45 s".
func roundUp(d time.Duration) string {
	if d > time.Minute {
		return fmt.Sprintf("%d min", int((d+time.Minute-1)/time.Minute))
	}
	return fmt.Sprintf("%d s", int((d+time.Second-1)/time.Second))
}

// steamProfile finds a SteamID64 in a profile link
// (steamcommunity.com/profiles/7656…), so people can paste what they have.
var steamProfile = regexp.MustCompile(`steamcommunity\.com/profiles/(7656119[0-9]{10})`)

var steamID64 = regexp.MustCompile(`^7656119[0-9]{10}$`)

var minecraftName = regexp.MustCompile(`^[A-Za-z0-9_]{3,16}$`)

// normalizePlayer checks a player for srv's game and returns it as the
// games API wants it, or a message saying what's wrong.
func normalizePlayer(game, player string) (string, string) {
	player = strings.TrimSpace(player)
	switch game {
	case "valheim":
		if m := steamProfile.FindStringSubmatch(player); m != nil {
			return m[1], ""
		}
		if steamID64.MatchString(player) {
			return player, ""
		}
		if strings.Contains(player, "steamcommunity.com/id/") {
			return "", "That's a custom Steam link, which doesn't show the number. Ask them for their SteamID64 " +
				"(17 digits starting 7656119; steamid.io finds it from any profile link)."
		}
		return "", "Valheim needs a SteamID64: 17 digits starting 7656119, or a steamcommunity.com/profiles/… link."
	default:
		if minecraftName.MatchString(player) {
			return player, ""
		}
		return "", "That isn't a Minecraft username (3–16 letters, digits or _)."
	}
}

// whitelist answers /whitelist add|remove|list.
func (b *Bot) whitelist(ctx context.Context, in invocation, r responder) error {
	if ok, err := b.verified(in, r); !ok {
		return err
	}
	srv, ok, err := b.pickServer(ctx, in, r, true)
	if !ok {
		return err
	}
	private := in.sub == "list" // a list is for the asker; changes are for everyone to see
	var player string
	if in.sub != "list" {
		var problem string
		if player, problem = normalizePlayer(srv.Game, in.str("player")); problem != "" {
			return r.send(reply{private: true, content: problem})
		}
	}
	// RCON can take a few seconds: answer "thinking…" first.
	if err := r.later(private); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	if in.sub == "list" {
		players, err := b.games.Whitelist(ctx, srv.ID)
		if err != nil {
			return r.edit(reply{accent: failure, title: "Whitelist", content: gamesFailure(b, srv, err)})
		}
		return r.edit(whitelistCard(srv.Name, players))
	}
	res, err := b.games.EditWhitelist(ctx, srv.ID, player, in.sub == "add")
	if err != nil {
		return r.edit(reply{accent: failure, title: "Whitelist", content: gamesFailure(b, srv, err)})
	}
	b.log.Info("discord whitelist", "server", srv.ID, "player", player, "change", in.sub, "user", in.userName)
	msg := discordEscape(sentence(res.Output))
	detail := ""
	if res.RestartNeeded {
		detail = "Use `/restart` when nobody's playing."
	}
	return r.edit(reply{title: discordEscape(srv.Name) + " · Whitelist", accent: success, content: msg, detail: detail})
}

// gamesFailure words a games API error for Discord.
func gamesFailure(b *Bot, srv GameServer, err error) string {
	var ge *GamesError
	if errors.As(err, &ge) {
		return fmt.Sprintf("%s: %s", discordEscape(srv.Name), discordEscape(ge.Message))
	}
	b.log.Error("discord games call", "server", srv.ID, "err", err)
	return fmt.Sprintf("%s: I lost touch with the game servers. Try again in a bit.", discordEscape(srv.Name))
}

// sentence makes the game's answer read as one: a capital and a full stop.
func sentence(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return "Done."
	}
	r := []rune(s)
	r[0] = unicode.ToUpper(r[0])
	if !strings.ContainsRune(".!?", r[len(r)-1]) {
		r = append(r, '.')
	}
	return string(r)
}

// choice is one autocomplete suggestion.
type choice struct{ name, value string }

// complete suggests servers for the "server" option: the ones this
// command can use, matching what's typed (case-insensitive, anywhere in
// the name), at most 25 (Discord's limit). O(n) over a handful of servers.
func (b *Bot) complete(ctx context.Context, in invocation) []choice {
	if in.focused != "server" {
		return nil
	}
	lookup, cancel := context.WithTimeout(ctx, 1800*time.Millisecond)
	defer cancel()
	list, err := b.gameServers(lookup, 10*time.Second)
	if err != nil {
		return nil // an empty list; the command itself will explain
	}
	typed := strings.ToLower(in.str("server"))
	out := []choice{}
	for _, s := range list {
		if in.command == "whitelist" && !s.Whitelist {
			continue
		}
		if typed == "" || strings.Contains(strings.ToLower(s.Name), typed) || strings.Contains(s.ID, typed) {
			out = append(out, choice{s.Name, s.ID})
		}
		if len(out) == 25 {
			break
		}
	}
	return out
}

func compareFold(a, b string) int { return strings.Compare(strings.ToLower(a), strings.ToLower(b)) }

// onInteraction is discordgo's entry point. discordgo runs each event
// handler in its own goroutine, so a slow restart blocks nobody.
func (b *Bot) onInteraction(s *discordgo.Session, i *discordgo.InteractionCreate) {
	switch i.Type {
	case discordgo.InteractionMessageComponent:
		b.onSelect(s, i)
		return
	case discordgo.InteractionApplicationCommand, discordgo.InteractionApplicationCommandAutocomplete:
	default:
		return
	}
	in := toInvocation(i)
	ctx := context.Background()
	if i.Type == discordgo.InteractionApplicationCommandAutocomplete {
		choices := []*discordgo.ApplicationCommandOptionChoice{}
		for _, c := range b.complete(ctx, in) {
			choices = append(choices, &discordgo.ApplicationCommandOptionChoice{Name: c.name, Value: c.value})
		}
		err := s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
			Type: discordgo.InteractionApplicationCommandAutocompleteResult,
			Data: &discordgo.InteractionResponseData{Choices: choices},
		})
		if err != nil {
			b.log.Debug("discord autocomplete", "err", err)
		}
		return
	}
	if err := b.handle(ctx, in, &interactionResponder{s: s, i: i.Interaction}); err != nil {
		b.log.Warn("discord answer", "command", in.command, "err", err)
	}
}

// toInvocation turns discordgo's interaction into plain values.
func toInvocation(i *discordgo.InteractionCreate) invocation {
	data := i.ApplicationCommandData()
	in := invocation{command: data.Name, opts: map[string]any{}}
	opts := data.Options
	if len(opts) == 1 && opts[0].Type == discordgo.ApplicationCommandOptionSubCommand {
		in.sub, opts = opts[0].Name, opts[0].Options
	}
	for _, o := range opts {
		in.opts[o.Name] = o.Value // string, float64 (all JSON numbers), bool
		if o.Type == discordgo.ApplicationCommandOptionInteger {
			in.opts[o.Name] = o.IntValue()
		}
		if o.Focused {
			in.focused = o.Name
		}
	}
	u := i.User // in DMs
	if i.Member != nil {
		u = i.Member.User
		if i.Member.Nick != "" {
			in.userName = i.Member.Nick
		}
	}
	if u != nil {
		in.userID = u.ID
		if in.userName == "" {
			in.userName = u.GlobalName
		}
		if in.userName == "" {
			in.userName = u.Username
		}
	}
	return in
}

// interactionResponder answers through Discord's interaction API.
// Mentions never ping: replies name people, they don't summon them.
type interactionResponder struct {
	s *discordgo.Session
	i *discordgo.Interaction
}

var noPings = &discordgo.MessageAllowedMentions{Parse: []discordgo.AllowedMentionType{}}

func (r *interactionResponder) send(rep reply) error {
	return r.write(rep, false)
}

func (r *interactionResponder) later(private bool) error {
	return r.s.InteractionRespond(r.i, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseDeferredChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{Flags: flags(private)},
	})
}

func (r *interactionResponder) edit(rep reply) error {
	return r.write(rep, true)
}

func flags(private bool) discordgo.MessageFlags {
	if private {
		return discordgo.MessageFlagsEphemeral
	}
	return 0
}
