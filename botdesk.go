package discord

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"time"

	"github.com/Herrscherd/dctl"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher-contracts/i18n"
)

var _ gateway.BotDesk = (*Gateway)(nil)

const (
	defaultDeskWait   = 5 * time.Second
	inviteBase        = "https://discord.com/oauth2/authorize?"
	rolePrefix        = "@"
	inviteScope       = "bot applications.commands"
	permView          = dctl.Perm(1 << 10)
	permSend          = dctl.Perm(1 << 11)
	permEmbed         = dctl.Perm(1 << 14)
	permAttach        = dctl.Perm(1 << 15)
	invitePermissions = permView | permSend | permEmbed | permAttach
)

var errUnknownAgent = errors.New("the agent is not in the directory")

func deskActivities() []string {
	return []string{activityPlaying, activityListening, activityWatching}
}

// BotStanding reads how the own bot of agent stands on Discord.
func (g *Gateway) BotStanding(ctx context.Context, agent string, lang i18n.Language) (gateway.BotStanding, error) {
	bot, ok := g.ownBotOf(agent)
	if !ok {
		return gateway.BotStanding{}, gateway.ErrNoOwnBot
	}
	ctx, cancel := context.WithTimeout(ctx, g.deskTimeout())
	defer cancel()
	voice, _ := g.voiceOf(agent)
	read := &standingRead{g: g, bot: bot, agent: agent, lang: lang, voice: voice}
	return read.run(ctx), nil
}

// WriteBotProfile writes the given profile fields, or none when one is refused.
func (g *Gateway) WriteBotProfile(ctx context.Context, agent string, change gateway.BotProfileChange) error {
	bot, ok := g.ownBotOf(agent)
	if !ok {
		return gateway.ErrNoOwnBot
	}
	if err := validateProfile(change); err != nil {
		return err
	}
	guildID, err := profileGuild(ctx, bot.client, change)
	if err != nil {
		return err
	}
	if err := writeProfile(ctx, bot.client, guildID, change); err != nil {
		return err
	}
	g.facts.forget(agent)
	return nil
}

// RefreshBot sends the current presence of agent to its live connection, and asks for the message content when the agent answers in channels.
func (g *Gateway) RefreshBot(ctx context.Context, agent string) error {
	if _, ok := g.ownBotOf(agent); !ok {
		return gateway.ErrNoOwnBot
	}
	voice, ok := g.voiceOf(agent)
	if !ok {
		return errUnknownAgent
	}
	socket := g.voices.socketOf(agent)
	if socket == nil {
		return nil
	}
	if voice.Reply == gateway.ReplyInChannels {
		socket.requireContent()
	}
	return socket.setPresence(ctx, presenceFor(voice, &g.presenceSeen, g.log))
}

// RenameBot moves the bot of agent to newName on the live connection, and forgets the facts read under either name.
func (g *Gateway) RenameBot(_ context.Context, agent, newName string) error {
	if err := g.voices.rename(agent, newName); err != nil {
		return err
	}
	g.facts.forget(agent)
	g.facts.forget(newName)
	return nil
}

func (g *Gateway) ownBotOf(agent string) (ownBot, bool) {
	if g.voices == nil {
		return ownBot{}, false
	}
	return g.voices.ownOf(agent)
}

func (g *Gateway) deskTimeout() time.Duration {
	if g.deskWait > 0 {
		return g.deskWait
	}
	return defaultDeskWait
}

func (g *Gateway) voiceOf(agent string) (gateway.AgentVoice, bool) {
	if g.slash == nil || g.slash.ctrl == nil {
		return gateway.AgentVoice{}, false
	}
	for _, voice := range gateway.DirectoryVoices(g.slash.ctrl, gatewayKind) {
		if voice.Agent == agent {
			return voice, true
		}
	}
	return gateway.AgentVoice{}, false
}

func (g *Gateway) deskAccess() *accessPolicy {
	if g.slash == nil || g.slash.router == nil {
		return nil
	}
	return g.slash.router.acl
}

type standingRead struct {
	g      *Gateway
	bot    ownBot
	agent  string
	lang   i18n.Language
	voice  gateway.AgentVoice
	userID string
	out    gateway.BotStanding
}

func (r *standingRead) run(ctx context.Context) gateway.BotStanding {
	r.out.Application.ID = r.bot.appID
	r.out.Application.InviteURL = inviteURL(r.bot.appID)
	r.out.Handle = r.handle(ctx)
	guilds := r.guilds(ctx)
	facts := r.facts(ctx, guilds)
	r.out.Profile.About = facts.application.Description
	r.out.Profile.Banner = facts.banner
	r.out.Application.Intents = r.intents(facts.application)
	r.out.Commands = r.commands(facts.commands)
	r.out.Limits = gateway.BotLimits{Message: gatewayMaxLen, About: maxAboutRunes, Nickname: maxNicknameRunes}
	r.out.Statuses = r.statuses()
	r.out.Activities = r.activities()
	r.liveState()
	r.places(ctx)
	r.groups(ctx, guilds)
	if len(guilds) == 1 {
		r.server(ctx, guilds[0])
	}
	return r.out
}

func (r *standingRead) fail(what string, err error) {
	r.out.Partial = true
	r.g.log.Warn("bot standing read failed", "what", what, "err", errorLog(err))
}

func (r *standingRead) handle(ctx context.Context) string {
	user, err := r.bot.client.Self().Get(ctx)
	if err != nil {
		r.fail("self", err)
		return ""
	}
	r.userID = user.ID
	return user.Username
}

func (r *standingRead) guilds(ctx context.Context) []dctl.Guild {
	guilds, err := r.bot.client.Guilds().List(ctx)
	if err != nil {
		r.fail("guilds", err)
		return nil
	}
	return guilds
}

func (r *standingRead) facts(ctx context.Context, guilds []dctl.Guild) slowFacts {
	if facts, ok := r.g.facts.get(r.agent); ok {
		return facts
	}
	facts, complete := r.readFacts(ctx, guilds)
	if complete {
		r.g.facts.put(r.agent, facts)
	}
	return facts
}

func (r *standingRead) readFacts(ctx context.Context, guilds []dctl.Guild) (slowFacts, bool) {
	var facts slowFacts
	complete := true
	application, err := r.bot.client.Self().Application(ctx)
	if err != nil {
		r.fail("application", err)
		complete = false
	} else {
		facts.application = *application
	}
	commands, err := r.registeredCommands(ctx, guilds)
	if err != nil {
		r.fail("commands", err)
		complete = false
	}
	facts.commands = commands
	banner, err := bannerOf(ctx, r.bot.client)
	if err != nil {
		r.fail("banner", err)
		complete = false
	}
	facts.banner = banner
	return facts, complete
}

func (r *standingRead) registeredCommands(ctx context.Context, guilds []dctl.Guild) ([]dctl.RegisteredCommand, error) {
	if len(guilds) == 1 {
		scopes, err := r.bot.client.Self().ApplicationCommands(ctx, guilds[0].ID)
		if err != nil {
			return nil, err
		}
		return append(scopes.Global, scopes.Guild...), nil
	}
	global := r.bot.global
	if global == nil {
		global = r.bot.client
	}
	return global.Interactions().List(ctx)
}

func bannerOf(ctx context.Context, client *dctl.Client) (gateway.Picture, error) {
	asset, err := client.Self().BannerImage(ctx)
	if errors.Is(err, dctl.ErrNoBanner) {
		return gateway.Picture{}, nil
	}
	if err != nil {
		return gateway.Picture{}, err
	}
	config, format, err := decodePicture(asset.Data)
	if err != nil {
		return gateway.Picture{}, fmt.Errorf("decode banner: %w", err)
	}
	return gateway.Picture{Data: asset.Data, Format: format, Width: config.Width, Height: config.Height}, nil
}

func inviteURL(appID string) string {
	query := url.Values{}
	query.Set("client_id", appID)
	query.Set("scope", inviteScope)
	query.Set("permissions", strconv.FormatUint(uint64(invitePermissions), 10))
	return inviteBase + query.Encode()
}

func (r *standingRead) intents(application dctl.Application) []gateway.BotIntent {
	return []gateway.BotIntent{
		{Name: r.g.msgs.sayIn(r.lang, "discord.bot.intent.content", nil), Granted: application.MessageContentGranted()},
		{Name: r.g.msgs.sayIn(r.lang, "discord.bot.intent.presence", nil), Granted: application.PresenceGranted()},
		{Name: r.g.msgs.sayIn(r.lang, "discord.bot.intent.members", nil), Granted: application.ServerMembersGranted()},
	}
}

func (r *standingRead) commands(registered []dctl.RegisteredCommand) gateway.BotCommands {
	items := make([]gateway.BotCommand, 0, len(registered))
	for _, command := range registered {
		items = append(items, gateway.BotCommand{Name: command.Name, Description: []gateway.BotText{{Text: command.Description}}})
	}
	return gateway.BotCommands{Registered: len(registered) > 0, Items: items}
}

func (r *standingRead) statuses() []gateway.BotStatus {
	values := presenceStatuses()
	statuses := make([]gateway.BotStatus, 0, len(values))
	for _, status := range values {
		statuses = append(statuses, gateway.BotStatus{
			BotOption: gateway.BotOption{Value: status, Label: r.statusLabel(status)},
			Tone:      toneOf(status),
		})
	}
	return statuses
}

func (r *standingRead) statusLabel(status string) string {
	switch status {
	case presenceOnline:
		return r.g.msgs.sayIn(r.lang, "discord.bot.status.online", nil)
	case presenceIdle:
		return r.g.msgs.sayIn(r.lang, "discord.bot.status.idle", nil)
	case presenceDND:
		return r.g.msgs.sayIn(r.lang, "discord.bot.status.dnd", nil)
	}
	return r.g.msgs.sayIn(r.lang, "discord.bot.status.invisible", nil)
}

func toneOf(status string) contracts.Tone {
	switch status {
	case presenceOnline:
		return contracts.ToneSuccess
	case presenceIdle:
		return contracts.ToneWarning
	case presenceDND:
		return contracts.ToneDanger
	}
	return contracts.ToneDefault
}

func (r *standingRead) activities() []gateway.BotOption {
	values := deskActivities()
	options := make([]gateway.BotOption, 0, len(values))
	for _, activity := range values {
		options = append(options, gateway.BotOption{Value: activity, Label: r.activityLabel(activity)})
	}
	return options
}

func (r *standingRead) activityLabel(activity string) string {
	switch activity {
	case activityPlaying:
		return r.g.msgs.sayIn(r.lang, "discord.bot.activity.playing", nil)
	case activityListening:
		return r.g.msgs.sayIn(r.lang, "discord.bot.activity.listening", nil)
	}
	return r.g.msgs.sayIn(r.lang, "discord.bot.activity.watching", nil)
}

func (r *standingRead) liveState() {
	socket := r.g.voices.socketOf(r.agent)
	if socket == nil {
		return
	}
	state := socket.history.state()
	r.out.ConnectedAt = state.ConnectedAt
	r.out.Latency = state.Latency
	for _, event := range state.Events {
		r.out.Events = append(r.out.Events, gateway.BotEvent{At: event.at, Text: []gateway.BotText{{Text: r.eventText(event)}}})
	}
}

func (r *standingRead) eventText(event linkEvent) string {
	switch event.kind {
	case linkConnected:
		return r.g.msgs.sayIn(r.lang, "discord.bot.event.connected", nil)
	case linkReconnected:
		return r.g.msgs.sayIn(r.lang, "discord.bot.event.reconnected", map[string]any{"Count": int(event.after.Seconds())})
	case linkClosed:
		return r.g.msgs.sayIn(r.lang, "discord.bot.event.closed", nil)
	}
	return ""
}

func (r *standingRead) groups(ctx context.Context, guilds []dctl.Guild) {
	for _, guild := range guilds {
		roles, err := r.bot.client.Roles().List(ctx, guild.ID)
		if err != nil {
			r.fail("roles", err)
			continue
		}
		for _, role := range roles {
			if role.ID == guild.ID {
				continue
			}
			name := rolePrefix + role.Name
			if len(guilds) > 1 {
				name += " (" + guild.Name + ")"
			}
			r.out.Groups = append(r.out.Groups, gateway.BotGroup{ID: roleGroup(guild.ID, role.ID), Name: name})
		}
	}
}

func (r *standingRead) server(ctx context.Context, guild dctl.Guild) {
	r.out.Server = guild.Name
	r.nickname(ctx, guild.ID)
	r.permissions(ctx, guild.ID)
}

func (r *standingRead) nickname(ctx context.Context, guildID string) {
	if r.userID == "" {
		return
	}
	member, err := r.bot.client.Members().Get(ctx, guildID, r.userID)
	if err != nil {
		r.fail("nickname", err)
		return
	}
	r.out.Profile.Nickname = member.Nick
}

func (r *standingRead) permissions(ctx context.Context, guildID string) {
	perm, err := r.bot.client.Self().Permissions(ctx, guildID)
	if err != nil {
		r.fail("permissions", err)
		return
	}
	r.out.Permissions = []gateway.BotPermission{
		{
			Name:        r.g.msgs.sayIn(r.lang, "discord.bot.permission.view", nil),
			Granted:     grants(perm, permView),
			Consequence: r.g.msgs.sayIn(r.lang, "discord.bot.consequence.view", nil),
		},
		{
			Name:        r.g.msgs.sayIn(r.lang, "discord.bot.permission.send", nil),
			Granted:     grants(perm, permSend),
			Consequence: r.g.msgs.sayIn(r.lang, "discord.bot.consequence.send", nil),
		},
		{
			Name:        r.g.msgs.sayIn(r.lang, "discord.bot.permission.embed", nil),
			Granted:     grants(perm, permEmbed),
			Consequence: r.g.msgs.sayIn(r.lang, "discord.bot.consequence.embed", nil),
		},
		{
			Name:        r.g.msgs.sayIn(r.lang, "discord.bot.permission.attach", nil),
			Granted:     grants(perm, permAttach),
			Consequence: r.g.msgs.sayIn(r.lang, "discord.bot.consequence.attach", nil),
		},
	}
}

func grants(perm, bit dctl.Perm) bool {
	return perm.Has(dctl.PermAdministrator) || perm.Has(bit)
}

func (r *standingRead) places(ctx context.Context) {
	direct := r.place(
		r.g.msgs.sayIn(r.lang, "discord.bot.place.direct", nil),
		r.g.msgs.sayIn(r.lang, "discord.bot.trigger.direct", nil),
		r.voice.Reply != gateway.ReplyNever && !r.voice.Ignores.Private,
	)
	places := []gateway.BotPlace{direct}
	for _, channelID := range r.voice.Channels {
		places = append(places, r.place(r.channelName(ctx, channelID), r.trigger(), r.voice.Reply == gateway.ReplyInChannels))
	}
	r.out.Places = places
}

func (r *standingRead) channelName(ctx context.Context, channelID string) string {
	channel, err := r.bot.client.Channels().Get(ctx, channelID)
	if err != nil {
		r.fail("channel", err)
		return channelID
	}
	return "#" + channel.Name
}

func (r *standingRead) place(name, trigger string, answers bool) gateway.BotPlace {
	return gateway.BotPlace{
		Name:    name,
		Trigger: trigger,
		Who:     r.who(),
		Reply:   r.reply(),
		Answers: answers && !r.voice.Paused,
	}
}

func (r *standingRead) trigger() string {
	if r.voice.Reply == gateway.ReplyOnMention {
		return r.g.msgs.sayIn(r.lang, "discord.bot.trigger.mention", nil)
	}
	if r.voice.Reply == gateway.ReplyInChannels {
		return r.g.msgs.sayIn(r.lang, "discord.bot.trigger.channel", nil)
	}
	return r.g.msgs.sayIn(r.lang, "discord.bot.trigger.none", nil)
}

func (r *standingRead) reply() string {
	switch {
	case r.voice.Paused:
		return r.g.msgs.sayIn(r.lang, "discord.bot.reply.paused", nil)
	case r.voice.Reply == gateway.ReplyNever:
		return r.g.msgs.sayIn(r.lang, "discord.bot.reply.never", nil)
	}
	return r.g.msgs.sayIn(r.lang, "discord.bot.reply.answer", nil)
}

func (r *standingRead) who() string {
	access := r.g.deskAccess()
	if access != nil && access.openToEveryone() {
		return ""
	}
	return r.g.msgs.sayIn(r.lang, "discord.bot.who.listed", nil)
}
