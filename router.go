package discord

import (
	"context"
	"errors"
	"log/slog"
	"sync/atomic"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

type routerConfig struct {
	owner           string
	appID           string
	voices          *voiceBots
	contextMessages int
	playbook        string
	capabilities    []string
	agent           string
	access          accessSettings
	address         addressPolicy
	scope           sessionScope
}

type accessSettings struct {
	users    idSet
	roles    idSet
	channels idSet
	ignored  idSet
	allowAll bool
	bots     botPolicy
}

type router struct {
	ctrl  func() contracts.SessionControl
	c     client
	binds *bindStore
	sinks *sinks
	msgs  messages
	log   *slog.Logger
	cfg   routerConfig
	langs sessionLanguages
	acl   *accessPolicy

	houseContent atomic.Bool
	routes       routeCache
	slots        slotLocks
}

type job struct {
	conv   string
	thread bool
	parent string
	slot   string
	shared bool
	agent  string
}

func newRouter(ctrl func() contracts.SessionControl, api client, binds *bindStore, sinks *sinks, msgs messages, log *slog.Logger, cfg routerConfig) *router {
	if cfg.address.appID == "" {
		cfg.address.appID = cfg.appID
	}
	if cfg.agent == "" {
		for _, channel := range binds.channelsInMode(ambientMode) {
			log.Warn("ambient room refused: no persona agent is configured, so it answers nothing", "channel", channel)
		}
	}
	return &router{
		ctrl:  ctrl,
		c:     api,
		binds: binds,
		sinks: sinks,
		msgs:  msgs,
		log:   log,
		cfg:   cfg,
		langs: sessionLanguages{ctrl: ctrl, binds: binds},
		acl: &accessPolicy{
			log:      log,
			owner:    cfg.owner,
			selfID:   cfg.appID,
			voices:   cfg.voices,
			users:    cfg.access.users,
			roles:    cfg.access.roles,
			channels: cfg.access.channels,
			ignored:  cfg.access.ignored,
			allowAll: cfg.access.allowAll,
			bots:     cfg.access.bots,
		},
	}
}

func (r *router) kindOf(conv string, direct bool) chatKind {
	switch {
	case direct:
		return chatDM
	case r.binds.IsThread(addressOf(conv).channel):
		return chatThread
	default:
		return chatChannel
	}
}

func (r *router) mode(conv, parent string) channelMode {
	mode := r.storedMode(conv, parent)
	if mode == ambientMode && r.cfg.agent == "" {
		return offMode
	}
	return mode
}

func (r *router) storedMode(conv, parent string) channelMode {
	for _, channel := range []string{addressOf(conv).channel, parent} {
		if mode := r.binds.Mode(channel); mode.isSet() {
			return mode
		}
	}
	return normalMode
}

func (r *router) onMessage(ctx context.Context, msg messageCreate) {
	ctx = messagePrincipal(ctx, msg)
	ctrl := r.ctrl()
	if ctrl == nil || !msg.conversational() {
		return
	}
	if r.addressesAgentBot(msg) {
		return
	}
	parent := r.binds.Parent(msg.ChannelID)
	if !r.admittedBeforeRouting(msg, parent) {
		return
	}
	msg, ok := r.hydrated(ctx, ctrl, msg, parent, msg.ChannelID)
	if !ok {
		return
	}
	if r.voiceCaptured(ctx, ctrl, msg, parent) {
		return
	}
	if r.pendingAgentHolds(ctrl, msg, parent) {
		return
	}
	if !r.answersAsHouse(msg, parent) {
		return
	}
	kind := r.kindOf(msg.ChannelID, msg.direct())
	slot := r.cfg.scope.slot(kind, msg.ChannelID, msg.Author.ID)
	unlock := r.slots.lock(slot)
	defer unlock()
	if session := r.binds.Session(slot); session != "" {
		if r.fork(ctx, ctrl, session, msg) {
			return
		}
		if r.sendToBound(ctx, ctrl, session, msg.ChannelID, msg, r.cfg.scope.multiUser(kind)) {
			return
		}
		r.sinks.turns.forgetPlaybook(session)
		if err := r.binds.Unbind(slot); err != nil {
			r.noteSaveFailure(ctx, msg.ChannelID, err)
		}
	}
	r.ask(ctx, ctrl, msg)
}

func (r *router) admittedBeforeRouting(msg messageCreate, parent string) bool {
	return r.mode(msg.ChannelID, parent) != offMode && r.acl.permits(msg, parent, true)
}

func (r *router) answersAsHouse(msg messageCreate, parent string) bool {
	mode := r.mode(msg.ChannelID, parent)
	kind := r.kindOf(msg.ChannelID, msg.direct())
	if mode != ambientMode && !r.cfg.address.addressed(msg, kind, parent) {
		return false
	}
	return r.acl.permits(msg, parent, r.cfg.address.mentioned(msg))
}

const hydrateWindow = 5

func (r *router) hydrated(ctx context.Context, ctrl contracts.SessionControl, msg messageCreate, parent, conv string) (messageCreate, bool) {
	if !msg.blank() {
		return msg, true
	}
	if !r.blankMayMatter(ctrl, msg, parent) {
		return msg, false
	}
	msg = r.hydrate(ctx, msg, conv)
	if msg.blank() {
		r.log.Debug("blanked message dropped, content unreadable", "channel", msg.ChannelID, "message", msg.ID)
		return msg, false
	}
	return msg, true
}

func (r *router) hydrate(ctx context.Context, msg messageCreate, conv string) messageCreate {
	msgs, err := r.c.ReadMessages(ctx, conv, hydrateWindow, "")
	if err != nil {
		r.log.Warn("read blanked message failed", "err", err)
		return msg
	}
	for i := range msgs {
		prev := msgs[i]
		if prev.ID == msg.ID {
			msg.Content, msg.Attachments = prev.Content, prev.Attachments
			break
		}
	}
	return msg
}

func (r *router) ask(ctx context.Context, ctrl contracts.SessionControl, msg messageCreate) {
	r.askPlaced(ctx, ctrl, msg, r.binds.repoParent(msg.ChannelID), func() job { return r.place(ctx, msg) })
}

func (r *router) askPlaced(ctx context.Context, ctrl contracts.SessionControl, msg messageCreate, repoParent string, place func() job) {
	project := knownProject(r.binds.Repo(repoParent))
	task := place()
	r.sinks.at(task.conv).ack(ctx, msg.ChannelID, msg.ID, msg.Author.ID)
	r.bindOrFail(ctx, ctrl, task, project, msg)
}

func (r *router) noteSaveFailure(ctx context.Context, conv string, err error) {
	r.log.Warn("bind store save failed", "conv", conv, "err", err)
	texts := r.textsIn(conv)
	reason := texts.say("discord.bindings.write_failed", nil)
	if errors.Is(err, errStoreLocked) {
		reason = texts.say("discord.bindings.unreadable", nil)
	}
	r.sinks.at(conv).fail(ctx, reason)
}

func (r *router) bind(ctx context.Context, ctrl contracts.SessionControl, task job, project string, msg messageCreate) string {
	texts := r.textsIn(task.conv)
	if task.slot == "" {
		task.slot = task.conv
	}
	agent := r.cfg.agent
	if task.agent != "" {
		agent = task.agent
	}
	spec := contracts.CreateSession{
		Name:      sessionNameFor(task.slot),
		ChannelID: task.conv,
		Gateways:  []string{gatewayKind},
		Agent:     agent,
		Project:   project,
	}
	if _, err := ctrl.Create(ctx, spec); err != nil {
		if errors.Is(err, contracts.ErrStaySilent) {
			r.sinks.at(task.conv).quiet(ctx)
			return ""
		}
		return texts.explain(err, texts.say("discord.bind.failed", nil))
	}
	save := func(slot, session string) error { return r.binds.Bind(slot, session) }
	if task.thread {
		save = func(slot, session string) error { return r.binds.BindThread(slot, task.conv, task.parent, session) }
	}
	if err := save(task.slot, spec.Name); err != nil {
		r.noteSaveFailure(ctx, task.conv, err)
	}
	r.noteOpener(ctx, task.conv, spec.Name, incarnationNamed(ctrl, spec.Name), msg.Author.ID)
	asAuthor := messagePrincipal(ctx, msg)
	opening := &openingTurn{playbook: r.openingPlaybook(project)}
	if err := r.submit(asAuthor, ctrl, spec.Name, task.conv, msg, opening, task.shared); err != nil {
		r.undelivered(ctx, task.conv, spec.Name, msg.Author.Bot, err)
	}
	return ""
}

func (r *router) openingPlaybook(project string) string {
	if project == "" {
		return chooseProjectPlaybook
	}
	return r.cfg.playbook
}

func (r *router) undelivered(ctx context.Context, conv, session string, fromBot bool, err error) {
	if errors.Is(err, contracts.ErrStaySilent) {
		r.sinks.at(conv).quiet(ctx)
		return
	}
	if fromBot && !errors.Is(err, contracts.ErrNoSession) {
		r.log.Warn("a buffered bot message was refused by the core", "conv", conv, "err", errorLog(err))
		r.sinks.at(conv).fail(ctx, "")
		return
	}
	if !errors.Is(err, contracts.ErrNoSession) {
		r.sinks.at(conv).fail(ctx, r.refusalText(conv, err))
		return
	}
	r.log.Warn("buffered message not delivered to the new session", "session", session, "conv", conv)
	r.sinks.at(conv).fail(ctx, r.textsIn(conv).say("discord.undelivered", nil))
}

func (r *router) refusalText(conv string, err error) string {
	texts := r.textsIn(conv)
	return texts.explain(err, texts.say("discord.undelivered", nil))
}

func (r *router) onChoicePick(ctx context.Context, conv, user string, direct bool, value string) string {
	ctrl := r.ctrl()
	if ctrl == nil {
		return r.textsIn(conv).say("discord.choice.gone", nil)
	}
	session := r.sessionOf(ctrl, conv, user, direct)
	if _, err := ctrl.Dispatch(ctx, []string{sessionVerb, "pick", "--name=" + session, "--value=" + value}); err != nil {
		texts := r.textsIn(conv)
		return texts.explain(err, texts.say("discord.choice.refused", nil))
	}
	return ""
}

func (r *router) noteOpener(ctx context.Context, conv, session, incarnation, userID string) {
	if err := r.binds.SetOpener(session, incarnation, userID); err != nil {
		r.noteSaveFailure(ctx, conv, err)
	}
}

func incarnationNamed(ctrl contracts.SessionControl, name string) string {
	sessions := ctrl.Sessions()
	for index := range sessions {
		if sessions[index].Name == name {
			return sessions[index].Incarnation
		}
	}
	return ""
}

func (r *router) sessionOf(ctrl contracts.SessionControl, conv, user string, direct bool) string {
	if session := r.boundSession(ctrl, conv, user, direct); session != "" {
		return session
	}
	return conv
}

func (r *router) boundSession(ctrl contracts.SessionControl, conv, user string, direct bool) string {
	if s := r.binds.Session(r.cfg.scope.slot(r.kindOf(conv, direct), conv, user)); s != "" {
		return s
	}
	if s := r.binds.Session(conv); s != "" {
		return s
	}
	items := ctrl.Sessions()
	for i := range items {
		item := items[i]
		if item.ChannelID == conv {
			return item.Name
		}
	}
	return ""
}

func (r *router) sendToBound(ctx context.Context, ctrl contracts.SessionControl, session, conv string, msg messageCreate, shared bool) bool {
	err := r.submit(ctx, ctrl, session, conv, msg, nil, shared)
	switch {
	case err == nil:
		return true
	case errors.Is(err, contracts.ErrNoSession):
		return false
	case errors.Is(err, contracts.ErrStaySilent):
		return true
	case msg.Author.Bot:
		r.log.Warn("a bot message was refused by the core", "conv", conv, "err", errorLog(err))
		return true
	default:
		r.post(ctx, conv, r.refusalText(conv, err))
		return true
	}
}

func (r *router) submit(ctx context.Context, ctrl contracts.SessionControl, session, conv string, msg messageCreate, opening *openingTurn, shared bool) error {
	ref := r.reference(ctx, msg)
	inbound := contracts.Inbound{
		Conversation: contracts.Conversation{Gateway: gatewayKind, ID: conv},
		Author:       msg.Author.Username,
		AuthorID:     msg.Author.ID,
		Text:         msg.Content,
		Attachments:  attachmentsOf(msg, ref),
		MessageID:    contracts.MessageID(msg.ID),
		Context:      r.turnContext(ctx, msg, ref, opening, shared),
	}
	trigger := pendingTrigger{
		ref:  msgRef{ch: msg.ChannelID, id: msg.ID, author: msg.Author.ID},
		who:  inbound.Author,
		text: inbound.Text,
	}
	due := opening == nil && r.sinks.turns.takePlaybook(session)
	if due {
		inbound.Context.Playbook = r.cfg.playbook
	}
	if err := r.sendTriggered(ctx, ctrl, session, trigger, inbound); err != nil {
		if due {
			r.sinks.turns.armPlaybook(session)
		}
		return err
	}
	r.binds.NoteParticipant(session, conv, msg.Author.ID)
	return nil
}

func (r *router) sendTriggered(ctx context.Context, ctrl contracts.SessionControl, session string, trigger pendingTrigger, inbound contracts.Inbound) error {
	turns := r.sinks.turns
	unlock := turns.sendLock(session)
	defer unlock()
	turns.queueTrigger(session, trigger)
	if err := ctrl.Send(ctx, session, inbound); err != nil {
		turns.withdrawTrigger(session, trigger)
		return err
	}
	return nil
}

func (r *router) textsIn(conv string) messages {
	return r.langs.messagesFor(conv, r.msgs)
}

func (r *router) post(ctx context.Context, channel, text string) {
	for _, part := range splitText(text, r.cfg.voices.textLimit(channel)) {
		if _, err := r.c.Send(ctx, channel, part); err != nil {
			r.log.Warn("post failed", "err", err)
			return
		}
	}
}
