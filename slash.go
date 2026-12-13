package discord

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/Herrscherd/dctl"
	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
)

type slash struct {
	log    *slog.Logger
	ix     *dctl.Interactions
	reg    *dctl.Registry
	allow  *allowStore
	binds  *bindStore
	ctrl   contracts.SessionControl
	comp   acker
	router *router
	socket *ws
	attach func(context.Context)
	msgs   messages
}

type acker interface {
	Ack(ctx context.Context, id, token, content string) error
}

func newSlash(ix *dctl.Interactions, comp acker, gatewayURL, token string, allow *allowStore, binds *bindStore, msgs messages, log *slog.Logger) *slash {
	handler := &slash{log: log, ix: ix, comp: comp, reg: ix.Registry(), allow: allow, binds: binds, msgs: msgs}
	handler.socket = newWS(gatewayURL, token, log, handler.onInteraction, handler.onMessage, handler.onGone)
	lab := newLabels(msgs)
	handler.reg.
		Add(commandSet(lab), handler.handleSet).
		Add(commandSession(lab), handler.handleSession).
		Add(commandService(lab), handler.handleService).
		Add(commandAllow(lab), handler.handleAllow).
		Add(commandStop(lab), handler.handleStop).
		Add(commandVerbosity(lab), handler.handleVerbosity).
		Add(commandMode(lab), handler.handleMode).
		Autocomplete("session", handler.autoSession)
	return handler
}

func (s *slash) start(ctx context.Context) {
	syncDone := make(chan struct{})
	go func() {
		defer close(syncDone)
		s.sync(ctx)
	}()
	attached := make(chan struct{})
	go func() {
		defer close(attached)
		if s.attach != nil {
			s.attach(ctx)
		}
	}()
	s.socket.run(ctx)
	<-attached
	<-syncDone
}

func syncBackoffs() []time.Duration {
	return []time.Duration{5 * time.Second, 30 * time.Second, 2 * time.Minute}
}

func (s *slash) sync(ctx context.Context) { syncWithRetry(ctx, s.reg.Sync, s.log, syncBackoffs()) }

func syncWithRetry(ctx context.Context, syncOnce func(context.Context) error, log *slog.Logger, backoff []time.Duration) {
	for attempt := 0; ; attempt++ {
		err := syncOnce(ctx)
		if err == nil {
			return
		}
		if attempt == len(backoff) {
			log.Error("command sync gave up", "attempts", attempt+1, "err", err)
			return
		}
		log.Warn("command sync failed, retrying", "err", err, "retry_in", backoff[attempt].String())
		select {
		case <-time.After(backoff[attempt]):
		case <-ctx.Done():
			return
		}
	}
}

func (s *slash) onMessage(ctx context.Context, msg messageCreate) {
	if s.router != nil {
		s.router.onMessage(ctx, msg)
	}
}

func (s *slash) onGone(ctx context.Context, channelID string) {
	if s.router != nil {
		s.router.onChannelGone(ctx, channelID)
	}
}

func (s *slash) onComponent(ctx context.Context, interaction dctl.Interaction) {
	if s.router == nil {
		return
	}
	if !s.allow.Allowed(interaction.UserID()) {
		s.ackComponent(ctx, interaction, s.msgs.say("discord.menu.not_allowed", nil))
		return
	}
	msg, ok := s.componentReply(ctx, interaction, firstValue(interaction.Data.Values))
	if !ok {
		return
	}
	s.ackComponent(ctx, interaction, msg)
}

func (s *slash) componentReply(ctx context.Context, interaction dctl.Interaction, value string) (string, bool) {
	if channel, ok := ParseBindCustomID(interaction.Data.CustomID); ok {
		return s.router.onBindPick(ctx, channel, interaction.UserID(), value), true
	}
	session, ok := ParseChoiceCustomID(interaction.Data.CustomID)
	if !ok {
		return "", false
	}
	if msg := s.router.onChoicePick(ctx, session, interaction.UserID(), interaction.GuildID == "", value); msg != "" {
		return msg, true
	}
	return s.msgs.say("discord.choice.saved", map[string]any{"Value": neutralise(value)}), true
}

func (s *slash) ackComponent(ctx context.Context, interaction dctl.Interaction, msg string) {
	if s.comp == nil {
		return
	}
	if err := s.comp.Ack(ctx, interaction.ID, interaction.Token.Reveal(), msg); err != nil {
		s.log.Warn("acknowledge component failed", "err", err)
	}
}

func firstValue(values []string) string {
	if len(values) == 0 {
		return ""
	}
	return values[0]
}

func (s *slash) onInteraction(ctx context.Context, interaction dctl.Interaction) {
	ctx = contracts.WithPrincipal(ctx, principalOf(interaction))
	if interaction.Type == dctl.InteractionComponent {
		s.onComponent(ctx, interaction)
		return
	}
	if interaction.Type == dctl.InteractionAutocomplete {
		if !s.allow.Allowed(interaction.UserID()) {
			if err := s.ix.RespondAutocomplete(ctx, interaction.ID, interaction.Token.Reveal(), nil); err != nil {
				s.log.Warn("answer autocomplete failed", "err", err)
			}
			return
		}
		choices, err := s.reg.DispatchAutocomplete(ctx, interaction)
		if err != nil {
			s.log.Warn("autocomplete failed", "err", err)
			return
		}
		if err := s.ix.RespondAutocomplete(ctx, interaction.ID, interaction.Token.Reveal(), choices); err != nil {
			s.log.Warn("answer autocomplete failed", "err", err)
		}
		return
	}
	if _, err := s.reg.Dispatch(ctx, interaction); err != nil {
		s.log.Warn("dispatch interaction failed", "err", err)
	}
}

func (s *slash) routeAndDispatch(ctx context.Context, interaction dctl.Interaction) {
	s.dispatch(ctx, interaction, argsOf(interaction.Data))
}

func argsOf(data dctl.InteractionData) []string {
	path, leaves := route(data)
	return append(path, flagsFrom(leaves)...)
}

func (s *slash) handleSet(ctx context.Context, interaction dctl.Interaction) (dctl.Response, error) {
	if !s.gate(ctx, interaction) {
		return dctl.Response{}, nil
	}
	s.routeAndDispatch(ctx, interaction)
	return dctl.Response{}, nil
}

func (s *slash) handleService(ctx context.Context, interaction dctl.Interaction) (dctl.Response, error) {
	if !s.gate(ctx, interaction) {
		return dctl.Response{}, nil
	}
	s.routeAndDispatch(ctx, interaction)
	return dctl.Response{}, nil
}

func (s *slash) handleSession(ctx context.Context, interaction dctl.Interaction) (dctl.Response, error) {
	if !s.gate(ctx, interaction) {
		return dctl.Response{}, nil
	}
	texts := s.texts(interaction)
	path, _ := route(interaction.Data)
	if len(path) >= 3 && path[1] == "allow" {
		name, _ := interaction.Data.Opt("name")
		user, _ := interaction.Data.Opt("user")
		switch path[2] {
		case "add":
			s.respond(ctx, interaction, s.saveNote(texts, s.allow.AddSession(name, user), "allow store", texts.say("discord.allow.session_added", map[string]any{mentionArg: mention(user), nameArg: neutralise(name)})))
		case "remove":
			s.respond(ctx, interaction, s.saveNote(texts, s.allow.RemoveSession(name, user), "allow store", texts.say("discord.allow.session_removed", map[string]any{mentionArg: mention(user), nameArg: neutralise(name)})))
		case "list":
			s.respond(ctx, interaction, listUsers(texts, texts.say("discord.allow.label_session", map[string]any{nameArg: neutralise(name)}), s.allow.ListSession(name)))
		}
		return dctl.Response{}, nil
	}
	s.routeAndDispatch(ctx, interaction)
	return dctl.Response{}, nil
}

func (s *slash) handleAllow(ctx context.Context, interaction dctl.Interaction) (dctl.Response, error) {
	if !s.gate(ctx, interaction) {
		return dctl.Response{}, nil
	}
	texts := s.texts(interaction)
	path, _ := route(interaction.Data)
	user, _ := interaction.Data.Opt("user")
	switch lastOf(path) {
	case "add":
		s.respond(ctx, interaction, s.saveNote(texts, s.allow.AddGlobal(user), "allow store", texts.say("discord.allow.global_added", map[string]any{mentionArg: mention(user)})))
	case "remove":
		s.respond(ctx, interaction, s.saveNote(texts, s.allow.RemoveGlobal(user), "allow store", texts.say("discord.allow.global_removed", map[string]any{mentionArg: mention(user)})))
	case "list":
		s.respond(ctx, interaction, listUsers(texts, texts.say("discord.allow.label_global", nil), s.allow.ListGlobal()))
	}
	return dctl.Response{}, nil
}

func (s *slash) handleStop(ctx context.Context, interaction dctl.Interaction) (dctl.Response, error) {
	if !s.gate(ctx, interaction) {
		return dctl.Response{}, nil
	}
	s.respond(ctx, interaction, s.stop(s.texts(interaction), interaction.ChannelID, interaction.UserID(), interaction.GuildID == ""))
	return dctl.Response{}, nil
}

func (s *slash) stop(texts messages, channel, user string, direct bool) string {
	if s.ctrl == nil || s.router == nil {
		return texts.say("discord.control.unavailable", nil)
	}
	if !s.ctrl.Interrupt(s.router.sessionOf(s.ctrl, channel, user, direct)) {
		return texts.say("discord.stop.none", nil)
	}
	return withEmoji(texts.head(headStop), texts.say("discord.stop.done", nil))
}

func (s *slash) handleVerbosity(ctx context.Context, interaction dctl.Interaction) (dctl.Response, error) {
	if !s.gate(ctx, interaction) {
		return dctl.Response{}, nil
	}
	level, _ := interaction.Data.Opt("level")
	s.respond(ctx, interaction, s.setVerbosity(s.texts(interaction), interaction.ChannelID, level))
	return dctl.Response{}, nil
}

func (s *slash) setVerbosity(texts messages, channel, level string) string {
	if !knownLevel(level) {
		return texts.say("discord.verbosity.unknown", map[string]any{"Level": neutralise(level)})
	}
	if s.binds == nil {
		return texts.say("discord.store.unavailable", nil)
	}
	return s.saveNote(texts, s.binds.SetLevel(channel, level), "bind store", texts.say("discord.verbosity.set", map[string]any{"Level": neutralise(level)}))
}

func (s *slash) handleMode(ctx context.Context, interaction dctl.Interaction) (dctl.Response, error) {
	if !s.gate(ctx, interaction) {
		return dctl.Response{}, nil
	}
	mode, _ := interaction.Data.Opt("mode")
	s.respond(ctx, interaction, s.setMode(s.texts(interaction), interaction.ChannelID, mode))
	return dctl.Response{}, nil
}

func (s *slash) setMode(texts messages, channel, mode string) string {
	if s.binds == nil {
		return texts.say("discord.store.unavailable", nil)
	}
	if !knownMode(mode) {
		return texts.say("discord.mode.unknown", map[string]any{"Mode": neutralise(mode)})
	}
	if mode == ambientMode && s.agent() == "" {
		return texts.say("discord.mode.ambient_refused", nil)
	}
	if mode != normalMode {
		if err := s.binds.UnbindAll(channel); err != nil {
			s.log.Warn("bind store save failed", "err", err)
		}
	}
	switch mode {
	case supportMode:
		return s.saveNote(texts, s.binds.SetMode(channel, supportMode), "bind store", texts.say("discord.mode.support", nil))
	case ambientMode:
		return s.saveNote(texts, s.binds.SetMode(channel, ambientMode), "bind store", texts.say("discord.mode.ambient", nil))
	case offMode:
		return s.saveNote(texts, s.binds.SetMode(channel, offMode), "bind store", texts.say("discord.mode.off", nil))
	}
	return s.saveNote(texts, s.binds.SetMode(channel, ""), "bind store", texts.say("discord.mode.normal", nil))
}

func (s *slash) agent() string {
	if s.router == nil {
		return ""
	}
	return s.router.cfg.agent
}

func (s *slash) autoSession(ctx context.Context, ix dctl.Interaction) ([]dctl.AutocompleteChoice, error) {
	focused, typed, _ := ix.Data.Focused()
	switch focused {
	case hostOption:
		return s.autoHosts(ctx, typed), nil
	case modelOption:
		return s.autoModels(ctx, typed), nil
	}
	var out []dctl.AutocompleteChoice
	items := s.sessions()
	for i := range items {
		item := items[i]
		if !matchesTyped(typed, item.Name) {
			continue
		}
		if choice, fits := choiceFor(item.Name, item.Name); fits {
			out = append(out, choice)
		}
	}
	return out, nil
}

func (s *slash) gate(ctx context.Context, interaction dctl.Interaction) bool {
	if s.allow.Allowed(interaction.UserID()) {
		return true
	}
	s.respond(ctx, interaction, s.texts(interaction).say("discord.gate.denied", nil))
	return false
}

func (s *slash) texts(interaction dctl.Interaction) messages {
	return s.msgs.in(s.replyLanguage(interaction))
}

func (s *slash) replyLanguage(interaction dctl.Interaction) i18n.Language {
	lang, err := i18n.ParseLanguage(string(interaction.Locale))
	if err != nil {
		return s.msgs.lang
	}
	return lang
}

func (s *slash) sessions() []contracts.SessionInfo {
	if s.ctrl == nil {
		return nil
	}
	return s.ctrl.Sessions()
}

func (s *slash) dispatch(ctx context.Context, interaction dctl.Interaction, args []string) {
	token := interaction.Token.Reveal()
	if err := s.ix.Defer(ctx, interaction.ID, token, true); err != nil {
		s.log.Warn("defer interaction failed", "err", err)
		return
	}
	out := s.run(ctx, s.texts(interaction), args)
	appID, err := s.ix.AppID(ctx)
	if err != nil {
		s.log.Warn("resolve application id for the response failed", "err", err)
		return
	}
	if err := s.ix.EditResponse(ctx, appID, token, dctl.Response{Content: out}); err != nil {
		s.log.Warn("edit interaction response failed", "err", err)
	}
}

func (s *slash) run(ctx context.Context, texts messages, args []string) string {
	if s.ctrl == nil {
		return texts.say("discord.control.unavailable", nil)
	}
	result, err := s.ctrl.Dispatch(ctx, args)
	if err != nil {
		return texts.noticeText(texts.lang, contracts.NoticeOf(err))
	}
	if notice, ok := result.Notice(); ok {
		return texts.noticeText(texts.lang, notice)
	}
	return s.dataText(texts, result.Data())
}

func (s *slash) dataText(texts messages, data any) string {
	if data == nil {
		return texts.say("discord.run.done", nil)
	}
	text := fmt.Sprint(data)
	if text == "" {
		return texts.say("discord.run.done", nil)
	}
	return text
}

func (s *slash) respond(ctx context.Context, ix dctl.Interaction, content string) {
	if err := s.ix.Respond(ctx, ix.ID, ix.Token.Reveal(), dctl.Response{Content: content, Ephemeral: true}); err != nil {
		s.log.Warn("respond to interaction failed", "err", err)
	}
}

const (
	optSubCommand      = 1
	optSubCommandGroup = 2
	optBoolean         = 5
)

func (s *slash) saveNote(texts messages, err error, store, ok string) string {
	if err == nil {
		return ok
	}
	s.log.Warn("store save failed", "store", store, "err", err)
	if errors.Is(err, errStoreLocked) {
		return ok + " " + texts.say("discord.save.unreadable", nil)
	}
	return ok + " " + texts.say("discord.save.lost", nil)
}

func route(data dctl.InteractionData) ([]string, []dctl.InteractionOption) {
	path := []string{data.Name}
	opts := data.Options
	for {
		var next *dctl.InteractionOption
		for index := range opts {
			if opts[index].Type == optSubCommand || opts[index].Type == optSubCommandGroup {
				next = &opts[index]
				break
			}
		}
		if next == nil {
			break
		}
		path = append(path, next.Name)
		opts = next.Options
	}
	return path, opts
}

func flagsFrom(leaves []dctl.InteractionOption) []string {
	var out []string
	for _, leaf := range leaves {
		if leaf.Type == optBoolean {
			if b, ok := leaf.Value.(bool); ok && b {
				out = append(out, "--"+leaf.Name)
			}
			continue
		}
		out = append(out, valueFlag(leaf.Name, valStr(leaf.Value))...)
	}
	return out
}

func valueFlag(name, value string) []string {
	if strings.HasPrefix(value, "-") {
		return []string{"--" + name + "=" + value}
	}
	return []string{"--" + name, value}
}

func valStr(v any) string {
	switch typed := v.(type) {
	case string:
		return typed
	case bool:
		return strconv.FormatBool(typed)
	case float64:
		return strconv.FormatFloat(typed, 'f', -1, 64)
	default:
		return fmt.Sprint(typed)
	}
}

func listUsers(texts messages, label string, users []string) string {
	if len(users) == 0 {
		return texts.say("discord.allow.empty", map[string]any{"Label": label})
	}
	mentions := make([]string, 0, len(users))
	for _, u := range users {
		mentions = append(mentions, mention(u))
	}
	return texts.say("discord.allow.list", map[string]any{"Label": label, "Mentions": strings.Join(mentions, ", ")})
}

func mention(userID string) string {
	return "<@" + userID + ">"
}

func lastOf(path []string) string {
	if len(path) == 0 {
		return ""
	}
	return path[len(path)-1]
}
