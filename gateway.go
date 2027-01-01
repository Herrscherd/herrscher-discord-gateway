package discord

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/Herrscherd/dctl"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher-contracts/i18n"
)

const gatewayKind = "discord"

type client interface {
	Send(ctx context.Context, channelID, content string) (*dctl.Message, error)
	SendOperatorOnly(ctx context.Context, channelID, content string) (*dctl.Message, error)
	Reply(ctx context.Context, channelID, replyTo, content string) (*dctl.Message, error)
	SendFiles(ctx context.Context, channelID, content string, files []dctl.File) (*dctl.Message, error)
	ReplyFiles(ctx context.Context, channelID, replyTo, content string, files []dctl.File) (*dctl.Message, error)
	React(ctx context.Context, channelID, messageID, emoji string) error
	Unreact(ctx context.Context, channelID, messageID, emoji string) error
	SendSelectMenu(ctx context.Context, channelID, replyTo, content, customID string, options []dctl.SelectOption) (*dctl.Message, error)
	ReadMessages(ctx context.Context, channelID string, limit int, after string) ([]dctl.Message, error)
	GetMessage(ctx context.Context, channelID, messageID string) (*dctl.Message, error)
	CreatePrivateThread(ctx context.Context, channelID, name string) (string, error)
	AddThreadMember(ctx context.Context, threadID, userID string) error
	StartThread(ctx context.Context, channelID, messageID, name string) (string, error)
	EditMessage(ctx context.Context, channelID, messageID, content string) (*dctl.Message, error)
	DeleteMessage(ctx context.Context, channelID, messageID string) error
	DeleteChannel(ctx context.Context, channelID string) error
	ActiveThreads(ctx context.Context, channelID string) ([]dctl.Channel, error)
	ArchiveThread(ctx context.Context, threadID string) error
	UnarchiveThread(ctx context.Context, threadID string) error
	PinnedMessages(ctx context.Context, channelID string) ([]dctl.Message, error)
	PinMessage(ctx context.Context, channelID, messageID string) error
	UnpinMessage(ctx context.Context, channelID, messageID string) error
}

var (
	_ gateway.Gateway                = (*Gateway)(nil)
	_ gateway.SessionControlReceiver = (*Gateway)(nil)
	_ gateway.Closer                 = (*Gateway)(nil)
	_ gateway.EventSink              = (*Gateway)(nil)
	_ gateway.RoutedEventSink        = (*Gateway)(nil)
	_ gateway.MessageEditor          = (*Gateway)(nil)
	_ gateway.NoticeSink             = (*Gateway)(nil)
	_ gateway.FileSender             = (*Gateway)(nil)
)

// Gateway adapts the Discord REST client to gateway.Gateway. When built from
// real config it also carries a slash runtime and a rendering sink, so it drives
// the slash surface (SessionControlReceiver) and renders the live turn stream
// (EventSink).
type Gateway struct {
	c     client
	run   lifetime
	log   *slog.Logger
	msgs  messages
	langs sessionLanguages
	slash *slash
	sinks *sinks
	dms   dmOpener

	owner   string
	selfID  string
	deletes bool
	banner  bannerStyle

	files        fileLimits
	voices       *voiceBots
	agents       agentConnector
	incarnations incarnationNames
	surface      slashSurface
	facts        factCache
	presenceSeen presenceWarnings
	deskWait     time.Duration
}

type fileLimits struct {
	single int64
	batch  int64
}

func defaultFileLimits() fileLimits {
	return fileLimits{single: maxFileBytes, batch: maxBatchBytes}
}

type agentConnector struct {
	wsURL  string
	newBot func(token string) *dctl.Client
}

type slashSurface struct {
	mu      sync.Mutex
	bound   bool
	closed  bool
	running *slashRuntime
}

// NewGateway returns a Gateway that sends through c, runs its slash surface on the
// lifetime run, renders its notices with msgs and logs to log. It starts no work: that begins when the host calls
// BindSessionControl.
func NewGateway(c client, run lifetime, msgs messages, log *slog.Logger) *Gateway {
	return &Gateway{c: c, run: run, msgs: msgs, log: log, banner: defaultBannerStyle, files: defaultFileLimits()}
}

// BindSessionControl receives the daemon's session controller and starts the
// gateway's runtime. Only the first binding takes effect: later bindings, and
// bindings after Close, are ignored. A gateway built without a slash runtime
// ignores every binding.
func (g *Gateway) BindSessionControl(ctrl gateway.SessionControl) {
	if g.slash == nil {
		return
	}
	g.surface.mu.Lock()
	if g.surface.closed || g.surface.bound {
		g.surface.mu.Unlock()
		return
	}
	g.surface.bound = true
	g.surface.mu.Unlock()

	voices := gateway.DirectoryVoices(ctrl, gatewayKind)
	g.slash.ctrl = ctrl
	contentHouse := houseNeedsContent(voices, tokenGiven)
	if contentHouse {
		g.slash.socket.intents |= intentMessageContent
	}
	if g.slash.router != nil {
		g.slash.router.setHouseContent(contentHouse)
	}

	g.surface.mu.Lock()
	defer g.surface.mu.Unlock()
	if g.surface.closed {
		return
	}
	bindings := g.expectAgents(voices)
	g.slash.attach = func(ctx context.Context) { g.attachAgents(ctx, voices, bindings) }
	g.surface.running = startSlashRuntime(g.run(), g.slash)
}

type agentBinding struct {
	voice gateway.AgentVoice
	slot  *agentSlot
}

func (g *Gateway) expectAgents(voices []gateway.AgentVoice) []agentBinding {
	candidates := agentBotVoices(voices)
	names := make([]string, 0, len(candidates))
	for _, voice := range candidates {
		names = append(names, voice.Agent)
	}
	slots := g.voices.expect(names)
	bindings := make([]agentBinding, 0, len(candidates))
	for index, voice := range candidates {
		bindings = append(bindings, agentBinding{voice: voice, slot: slots[index]})
	}
	return bindings
}

func agentBotVoices(voices []gateway.AgentVoice) []gateway.AgentVoice {
	var bots []gateway.AgentVoice
	for _, voice := range voices {
		if tokenGiven(voice) && validAgent(voice.Agent) {
			bots = append(bots, voice)
		}
	}
	return bots
}

func tokenGiven(voice gateway.AgentVoice) bool {
	return voice.Token.Valid()
}

func (g *Gateway) ownsBot(voice gateway.AgentVoice) bool {
	_, ok := g.voices.ownOf(voice.Agent)
	return ok
}

func houseNeedsContent(voices []gateway.AgentVoice, owned func(gateway.AgentVoice) bool) bool {
	for _, voice := range voices {
		if validAgent(voice.Agent) && voice.Reply == gateway.ReplyInChannels && !owned(voice) {
			return true
		}
	}
	return false
}

const appIDTimeout = 10 * time.Second

type resolvedAgent struct {
	slot  *agentSlot
	voice gateway.AgentVoice
	bot   *dctl.Client
	appID string
}

func (g *Gateway) attachAgents(ctx context.Context, voices []gateway.AgentVoice, bindings []agentBinding) {
	sockets := g.bindAgents(ctx, voices, bindings)
	var running sync.WaitGroup
	for _, socket := range sockets {
		running.Add(1)
		go func() {
			defer running.Done()
			socket.run(ctx)
		}()
	}
	running.Wait()
}

func (g *Gateway) bindAgents(ctx context.Context, voices []gateway.AgentVoice, bindings []agentBinding) []*ws {
	if g.voices == nil {
		return nil
	}
	g.warnInvalidAgentNames(voices)
	resolved := g.resolveAgents(ctx, bindings)
	g.settleHouseContent(voices)
	sockets := make([]*ws, 0, len(resolved))
	for index := range resolved {
		socket := g.agentSocket(resolved[index])
		g.voices.attach(resolved[index].slot, socket)
		sockets = append(sockets, socket)
	}
	return sockets
}

func (g *Gateway) settleHouseContent(voices []gateway.AgentVoice) {
	if g.slash == nil {
		return
	}
	content := houseNeedsContent(voices, g.ownsBot)
	if content && g.slash.socket != nil {
		g.slash.socket.requireContent()
	}
	if g.slash.router != nil {
		g.slash.router.setHouseContent(content)
	}
}

func (g *Gateway) agentSocket(agent resolvedAgent) *ws {
	var socket *ws
	onMessage := func(ctx context.Context, msg messageCreate) {
		g.slash.router.onAgentMessage(ctx, g.voices.nameOf(agent.slot), msg, socket.readsContent())
	}
	socket = newWS(g.agents.socketURL(), agent.voice.Token.Secret(), g.log, nil, onMessage, nil)
	if agent.voice.Reply == gateway.ReplyInChannels {
		socket.intents |= intentMessageContent
	}
	socket.presence = presenceFor(agent.voice, &g.presenceSeen, g.log)
	return socket
}

func (g *Gateway) resolveAgents(ctx context.Context, bindings []agentBinding) []resolvedAgent {
	results := make([]*resolvedAgent, len(bindings))
	var pending sync.WaitGroup
	for index, binding := range bindings {
		pending.Add(1)
		go func() {
			defer pending.Done()
			results[index] = g.resolveAgent(ctx, binding)
		}()
	}
	pending.Wait()
	var resolved []resolvedAgent
	for _, result := range results {
		if result != nil {
			resolved = append(resolved, *result)
		}
	}
	return resolved
}

func (g *Gateway) warnInvalidAgentNames(voices []gateway.AgentVoice) {
	for _, voice := range voices {
		if tokenGiven(voice) && !validAgent(voice.Agent) {
			g.log.Warn("agent name is not a valid bot name, the agent gets no bot of its own", "agent", voice.Agent)
		}
	}
}

func (g *Gateway) resolveAgent(ctx context.Context, binding agentBinding) *resolvedAgent {
	defer g.voices.settle(binding.slot)
	bot := g.agents.botFor(binding.voice.Token.Secret())
	appID, err := appIDOf(ctx, bot)
	if err != nil {
		if ctx.Err() == nil {
			g.log.Warn("agent bot token rejected, the agent answers through the house bot", "agent", binding.voice.Agent, "err", err)
		}
		return nil
	}
	g.voices.register(binding.slot, bot, appID)
	g.voices.registerGlobal(binding.slot, g.agents.globalBotFor(binding.voice.Token.Secret()))
	return &resolvedAgent{slot: binding.slot, voice: binding.voice, bot: bot, appID: appID}
}

func appIDOf(ctx context.Context, bot *dctl.Client) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, appIDTimeout)
	defer cancel()
	return bot.Interactions().AppID(ctx)
}

func (a agentConnector) botFor(token string) *dctl.Client {
	if a.newBot != nil {
		return a.newBot(token)
	}
	return dctl.New(token, "")
}

func (a agentConnector) globalBotFor(token string) *dctl.Client {
	return dctl.New(token, "", dctl.WithGlobalCommands())
}

func (a agentConnector) socketURL() string {
	if a.wsURL != "" {
		return a.wsURL
	}
	return gatewayURL
}

// Close stops the slash runtime started by BindSessionControl and waits for its
// goroutines to return, bounded by ctx. It returns nil when no runtime was started.
// Once closed, the gateway never starts a runtime again.
func (g *Gateway) Close(ctx context.Context) error {
	g.surface.mu.Lock()
	g.surface.closed = true
	running := g.surface.running
	g.surface.mu.Unlock()
	if running == nil {
		return nil
	}
	return running.stop(ctx)
}

// Manifest describes the gateway to the host: its kind, its category, the
// capabilities Discord offers and the attachment hosts it accepts.
func (g *Gateway) Manifest() contracts.Manifest {
	manifest := gatewayManifest()
	manifest.AttachmentHosts = attachmentHostList()
	return manifest
}

func gatewayManifest() contracts.Manifest {
	return contracts.Manifest{
		Kind:         gatewayKind,
		DisplayName:  "Discord",
		Logo:         "discord",
		Category:     contracts.CategoryGateway,
		Capabilities: contracts.Capabilities{Reactions: true, SelectMenus: true, Replies: true},
	}
}

// EmitTo renders one live turn event into the conversation the host routed it
// to. It satisfies gateway.RoutedEventSink, which the host prefers over the
// flat EventSink, so each session renders into its own channel instead of one
// global default.
func (g *Gateway) EmitTo(conv contracts.Conversation, event contracts.Event) {
	if g.sinks == nil || conv.ID == "" {
		return
	}
	g.sinks.at(conv.ID).handle(event)
}

// Emit is the unrouted fallback for a host that does not route events. Without a
// conversation there is nothing to render into, so it drops rather than guessing
// a channel. It satisfies gateway.EventSink.
func (g *Gateway) Emit(contracts.Event) {}

// Post sends text as new messages in conv, split so that each part fits Discord's
// limit with the agent header of a voiced conversation. It returns the id of the
// first message sent, and an error that wraps the Discord failure.
func (g *Gateway) Post(ctx context.Context, conv contracts.Conversation, text string) (contracts.MessageID, error) {
	sent, err := g.sendParts(ctx, conv, "", splitText(text, g.voices.textLimit(conv.ID)))
	if err != nil {
		return sent, fmt.Errorf("discord post: %w", err)
	}
	return sent, nil
}

// Reply sends text as answers to replyTo in conv, split like Post. It returns the
// id of the first answer sent, and an error that wraps the Discord failure.
func (g *Gateway) Reply(ctx context.Context, conv contracts.Conversation, replyTo contracts.MessageID, text string) (contracts.MessageID, error) {
	sent, err := g.sendParts(ctx, conv, replyTo, splitText(text, g.voices.textLimit(conv.ID)))
	if err != nil {
		return sent, fmt.Errorf("discord reply: %w", err)
	}
	return sent, nil
}

// Notify renders notice in lang and posts it into conv. A zero lang renders in the
// operator's default language. It satisfies gateway.NoticeSink.
func (g *Gateway) Notify(ctx context.Context, conv contracts.Conversation, lang i18n.Language, notice contracts.Notice) (contracts.MessageID, error) {
	if !g.banner.publishes(notice.Code) {
		return "", nil
	}
	resolved := g.msgs.resolve(g.langs.pick(conv.ID, lang))
	text, renderErr := g.banner.render(g.msgs, resolved, notice)
	if renderErr != nil {
		text = g.msgs.renderFailed(resolved, notice, renderErr)
	}
	emoji := g.msgs.headIn(resolved, headFail)
	if renderErr == nil {
		emoji = g.msgs.headIn(resolved, noticeHead(notice.Code))
	}
	sent, err := g.sendParts(ctx, conv, "", chunkText(withEmoji(emoji, text), g.voices.textLimit(conv.ID)))
	if err != nil {
		return sent, err
	}
	if renderErr != nil {
		return sent, fmt.Errorf("discord notify: %w: %w", gateway.ErrNoticeFallbackPosted, renderErr)
	}
	return sent, nil
}

// React adds emoji to msg in conv. It returns an error that wraps the Discord
// failure.
func (g *Gateway) React(ctx context.Context, conv contracts.Conversation, msg contracts.MessageID, emoji string) error {
	if err := g.c.React(ctx, conv.ID, string(msg), emoji); err != nil {
		return fmt.Errorf("discord react: %w", err)
	}
	return nil
}

// Menu sends prompt in reply to replyTo with a select menu of opts. The menu carries
// the choice custom id of conv, so a pick is routed back to conv's session. It
// returns an error that wraps the Discord failure.
func (g *Gateway) Menu(ctx context.Context, conv contracts.Conversation, replyTo contracts.MessageID, prompt string, opts []contracts.Choice) error {
	out := make([]dctl.SelectOption, 0, len(opts))
	for _, o := range opts {
		out = append(out, dctl.SelectOption{Label: o.Label, Value: o.Value})
	}
	parts := splitText(prompt, g.voices.menuLimit(conv.ID))
	lead, last := parts[:len(parts)-1], parts[len(parts)-1]
	if err := g.sendLeadParts(ctx, conv, replyTo, lead); err != nil {
		return fmt.Errorf("discord menu: %w", err)
	}
	if len(lead) > 0 {
		replyTo = ""
	}
	if _, err := g.c.SendSelectMenu(ctx, conv.ID, string(replyTo), last, ChoiceCustomID(conv.ID), out); err != nil {
		return fmt.Errorf("discord menu: %w", err)
	}
	return nil
}

func (g *Gateway) sendLeadParts(ctx context.Context, conv contracts.Conversation, replyTo contracts.MessageID, parts []string) error {
	_, err := g.sendEach(ctx, conv, replyTo, parts, true)
	return err
}

// Edit rewrites a message already sent. It satisfies gateway.MessageEditor.
func (g *Gateway) Edit(ctx context.Context, channelID, messageID, content string) error {
	if _, err := g.c.EditMessage(ctx, channelID, messageID, content); err != nil {
		return fmt.Errorf("discord edit: %w", err)
	}
	return nil
}

// Delete removes a message already sent. It satisfies gateway.MessageEditor.
func (g *Gateway) Delete(ctx context.Context, channelID, messageID string) error {
	if err := g.c.DeleteMessage(ctx, channelID, messageID); err != nil {
		return fmt.Errorf("discord delete: %w", err)
	}
	return nil
}

type discordClient struct{ c *dctl.Client }

func (d discordClient) Send(ctx context.Context, channelID, content string) (*dctl.Message, error) {
	return d.c.Messages().Send(ctx, channelID, withoutOperatorMark(content))
}

func (d discordClient) SendOperatorOnly(ctx context.Context, channelID, content string) (*dctl.Message, error) {
	return d.c.Messages().Send(ctx, channelID, operatorOnlyMark+withoutOperatorMark(content))
}

func (d discordClient) Reply(ctx context.Context, channelID, replyTo, content string) (*dctl.Message, error) {
	return d.c.Messages().Reply(ctx, channelID, replyTo, withoutOperatorMark(content))
}

func (d discordClient) SendFiles(ctx context.Context, channelID, content string, files []dctl.File) (*dctl.Message, error) {
	return d.c.Messages().SendFiles(ctx, channelID, withoutOperatorMark(content), files)
}

func (d discordClient) ReplyFiles(ctx context.Context, channelID, replyTo, content string, files []dctl.File) (*dctl.Message, error) {
	return d.c.Messages().ReplyFiles(ctx, channelID, replyTo, withoutOperatorMark(content), files)
}

func (d discordClient) React(ctx context.Context, channelID, messageID, emoji string) error {
	return d.c.Reactions().Add(ctx, channelID, messageID, emoji)
}

func (d discordClient) Unreact(ctx context.Context, channelID, messageID, emoji string) error {
	return d.c.Reactions().Remove(ctx, channelID, messageID, emoji)
}

func (d discordClient) SendSelectMenu(ctx context.Context, channelID, replyTo, content, customID string, options []dctl.SelectOption) (*dctl.Message, error) {
	return d.c.Components().SendSelectMenu(ctx, channelID, replyTo, withoutOperatorMark(content), customID, options)
}

func (d discordClient) ReadMessages(ctx context.Context, channelID string, limit int, after string) ([]dctl.Message, error) {
	return d.c.Messages().Read(ctx, channelID, limit, after)
}

func (d discordClient) GetMessage(ctx context.Context, channelID, messageID string) (*dctl.Message, error) {
	return d.c.Messages().Get(ctx, channelID, messageID)
}

func (d discordClient) CreatePrivateThread(ctx context.Context, channelID, name string) (string, error) {
	thread, err := d.c.Threads().StartPrivate(ctx, channelID, name)
	if err != nil {
		return "", err
	}
	if thread == nil {
		return "", nil
	}
	return thread.ID, nil
}

func (d discordClient) StartThread(ctx context.Context, channelID, messageID, name string) (string, error) {
	thread, err := d.c.Threads().Start(ctx, channelID, messageID, name)
	if err != nil {
		return "", err
	}
	if thread == nil {
		return "", nil
	}
	return thread.ID, nil
}

func (d discordClient) AddThreadMember(ctx context.Context, threadID, userID string) error {
	return d.c.Threads().AddMember(ctx, threadID, userID)
}

func (d discordClient) EditMessage(ctx context.Context, channelID, messageID, content string) (*dctl.Message, error) {
	return d.c.Messages().Edit(ctx, channelID, messageID, withoutOperatorMark(content))
}

func (d discordClient) DeleteMessage(ctx context.Context, channelID, messageID string) error {
	return messageAbsentAsGone(d.c.Messages().Delete(ctx, channelID, messageID))
}

const discordUnknownMessage = 10008

func messageAbsentAsGone(err error) error {
	if apiErr, ok := errors.AsType[*dctl.APIError](err); ok && apiErr.Code == discordUnknownMessage {
		return fmt.Errorf("%w: %w", gateway.ErrMessageAbsent, err)
	}
	return err
}

func (d discordClient) DeleteChannel(ctx context.Context, channelID string) error {
	return d.c.Channels().Delete(ctx, channelID)
}

func guildNameOf(guilds []dctl.Guild, guildID string) string {
	for _, guild := range guilds {
		if guild.ID == guildID {
			return guild.Name
		}
	}
	return ""
}

func (d discordClient) ActiveThreads(ctx context.Context, channelID string) ([]dctl.Channel, error) {
	parent, err := d.c.Channels().Get(ctx, channelID)
	if err != nil {
		return nil, err
	}
	return d.c.Threads().ActiveThreads(ctx, parent.GuildID, channelID)
}

func (d discordClient) ArchiveThread(ctx context.Context, threadID string) error {
	return d.c.Threads().Archive(ctx, threadID)
}

func (d discordClient) UnarchiveThread(ctx context.Context, threadID string) error {
	return d.c.Threads().Unarchive(ctx, threadID)
}

func (d discordClient) PinnedMessages(ctx context.Context, channelID string) ([]dctl.Message, error) {
	return d.c.Pins().List(ctx, channelID)
}

func (d discordClient) PinMessage(ctx context.Context, channelID, messageID string) error {
	return d.c.Pins().Pin(ctx, channelID, messageID)
}

func (d discordClient) UnpinMessage(ctx context.Context, channelID, messageID string) error {
	return d.c.Pins().Unpin(ctx, channelID, messageID)
}

func msgID(msg *dctl.Message) contracts.MessageID {
	if msg == nil {
		return ""
	}
	return contracts.MessageID(msg.ID)
}

// OwnerIdentity names the person who runs this bot, as the host links identities, or nothing when no owner is set.
func (g *Gateway) OwnerIdentity() string {
	if g.owner == "" {
		return ""
	}
	return principalPrefix + g.owner
}
