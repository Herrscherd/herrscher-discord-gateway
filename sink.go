package discord

import (
	"context"
	"log/slog"
	"strings"
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
)

const gatewayMaxLen = 2000

type renderClient interface {
	TextLimit(channelID string) int
	UpsertStatusMessage(ctx context.Context, channelID, messageID, content string) (string, error)
	Post(ctx context.Context, channelID, content string) error
	React(ctx context.Context, channelID, messageID, emoji string) error
	Unreact(ctx context.Context, channelID, messageID, emoji string) error
	Delete(ctx context.Context, channelID, messageID string) error
}

type sinkWiring struct {
	run   lifetime
	rc    renderClient
	owner string
	tidy  bool
	base  messages
	langs sessionLanguages
	rooms roomSessions
	log   *slog.Logger
}

type sink struct {
	sinkWiring

	ch    string
	level func() verbosity
	turns *turnBook
	steps *stepQueue

	msgs      messages
	localized bool

	pv    *progressView
	acked msgRef
}

type msgRef struct{ ch, id, author string }

func newSink(wiring sinkWiring, turns *turnBook, channel string, level func() verbosity) *sink {
	created := &sink{sinkWiring: wiring, turns: turns, ch: channel, level: level, msgs: wiring.base}
	created.steps = &stepQueue{run: wiring.run, log: wiring.log, prepare: created.prepareStep}
	return created
}

func (s *sink) prepareStep(kind string) {
	if kind == humanKind {
		s.endTurn()
	}
	s.localize()
}

func (s *sink) localize() {
	if s.localized {
		return
	}
	s.localized = true
	s.msgs = s.langs.messagesFor(s.ch, s.base)
	if s.pv != nil {
		s.pv.msgs = s.msgs
	}
}

func (s *sink) endTurn() {
	s.localized = false
}

type sinks struct {
	sinkWiring

	level func(conv string) verbosity
	turns *turnBook

	mu sync.Mutex
	m  map[string]*sink
}

func newSinks(wiring sinkWiring, level func(conv string) verbosity) *sinks {
	return &sinks{sinkWiring: wiring, level: level, turns: newTurnBook(), m: make(map[string]*sink)}
}

func (s *sinks) at(convID string) *sink {
	s.mu.Lock()
	defer s.mu.Unlock()
	if v := s.m[convID]; v != nil {
		return v
	}
	created := newSink(s.sinkWiring, s.turns, convID, func() verbosity { return s.level(convID) })
	s.m[convID] = created
	return created
}

func (s *sinks) drop(convID string) {
	s.mu.Lock()
	delete(s.m, convID)
	s.mu.Unlock()
}

func (s *sink) ack(ctx context.Context, channelID, messageID, author string) {
	ref := msgRef{ch: channelID, id: messageID, author: author}
	s.steps.dispatch(ctx, "ack", func() {
		if messageID == "" || s.acked == ref {
			return
		}
		s.addAck(ctx, ref)
	})
}

func (s *sink) addAck(ctx context.Context, ref msgRef) {
	ack := s.msgs.head(headAck)
	if ack == "" {
		return
	}
	s.clearAck(ctx, s.ch)
	if err := s.rc.React(ctx, ref.chOr(s.ch), ref.id, ack); err != nil {
		s.log.Warn("add ack reaction failed", "err", err)
		return
	}
	s.acked = ref
}

func (s *sink) quiet(ctx context.Context) {
	s.steps.dispatch(ctx, "quiet", func() {
		s.clearAck(ctx, s.ch)
	})
}

func (s *sink) fail(ctx context.Context, reason string) {
	s.steps.dispatch(ctx, "fail", func() {
		s.applyFail(ctx, reason)
	})
}

func (s *sink) onProject(incarnation string, body contracts.ProjectEvent) {
	if body.Project == "" {
		return
	}
	session, bound := s.rooms.current(s.ch, incarnation)
	if !bound {
		return
	}
	fresh, err := s.rooms.rememberProject(s.ch, body.Project)
	if err != nil {
		s.log.Warn("remember room project failed", "err", err)
		return
	}
	if fresh {
		s.turns.armPlaybook(session)
	}
}

func (s *sink) applyFail(ctx context.Context, reason string) {
	channel := s.closeProgress()
	s.swapAck(ctx, channel, headFail)
	if reason == "" {
		return
	}
	s.postParts(ctx, channel, s.mention(withEmoji(s.msgs.head(headFail), reason)))
}

func (s *sink) onPaused(ctx context.Context, incarnation string, body contracts.PausedEvent) {
	channel := s.closeProgress()
	s.swapAck(ctx, channel, headFail)
	if !s.turns.announcePause(s.pauseKey(incarnation), body.Reason) {
		return
	}
	s.postParts(ctx, channel, s.mention(withEmoji(s.msgs.head(headFail), s.msgs.pauseText(body.Reason))))
}

func (s *sink) closeProgress() string {
	if s.pv != nil {
		s.pv.flush(true)
		s.pv = nil
	}
	return s.acked.chOr(s.ch)
}

const humanKind = "event:human"

func (s *sink) handle(event contracts.Event) {
	ctx := s.run()
	s.steps.dispatch(ctx, "event:"+bodyKind(event.Body), func() {
		s.apply(ctx, event)
	})
}

func bodyKind(body contracts.EventBody) string {
	if body == nil {
		return ""
	}
	return string(body.Type())
}

func (s *sink) apply(ctx context.Context, event contracts.Event) {
	incarnation := event.SessionIncarnation
	switch body := event.Body.(type) {
	case contracts.HumanEvent:
		s.onHuman(ctx, s.turns.startTurn(s.turnSession(incarnation), body.MessageID))
	case contracts.PausedEvent:
		s.onPaused(ctx, incarnation, body)
	case contracts.StatusTextEvent:
		s.onStatus(body.Text)
	case contracts.StatusToolEvent:
		s.onStatus(body.Text)
	case contracts.ChunkEvent:
		s.onChunk(body.Text)
	case contracts.ResetEvent:
		s.onReset()
	case contracts.AbandonedEvent:
		s.onAbandoned(ctx, incarnation, body)
		s.endTurn()
	case contracts.ToolDoneEvent:
		s.onToolDone(body.ToolCall)
	case contracts.ProjectEvent:
		s.onProject(incarnation, body)
	case contracts.ReplyEvent:
		s.onReply(ctx, incarnation, body)
		s.endTurn()
	}
}

func (s *sink) onHuman(ctx context.Context, trigger msgRef) {
	if level := s.level(); level.rendersProgress() {
		s.pv = newProgressView(s.upsertStatus, level, time.Now(), s.msgs, s.log)
		s.pv.maxLen = s.rc.TextLimit(s.ch)
	}
	if trigger.id != "" && s.acked != trigger {
		s.addAck(ctx, trigger)
	}
}

func (s *sink) upsertStatus(id, content string) (string, error) {
	return s.rc.UpsertStatusMessage(s.run(), s.ch, id, content)
}

func (s *sink) onStatus(text string) {
	if s.pv == nil {
		return
	}
	s.pv.add(toolEvent(text))
}

func (s *sink) onChunk(text string) {
	if s.pv != nil {
		s.pv.add(backend.Event{Kind: "text", Detail: text})
	}
}

func (s *sink) onReset() {
	if s.pv != nil {
		s.pv.reset()
	}
}

func (s *sink) onAbandoned(ctx context.Context, incarnation string, body contracts.AbandonedEvent) {
	s.closeProgress()
	s.turns.forgetPause(s.channelPauseKey())
	dropped := s.turns.abandon(s.turnSession(incarnation), body.MessageID)
	if body.MessageID != "" && s.acked.id == body.MessageID {
		s.clearAck(ctx, s.ch)
	}
	if dropped.id != "" {
		s.failTrigger(ctx, dropped)
	}
}

func (s *sink) channelPauseKey() string {
	return "channel:" + s.ch
}

func (s *sink) pauseKey(incarnation string) string {
	if session := s.turnSession(incarnation); session != "" {
		return session
	}
	return s.channelPauseKey()
}

func (s *sink) failTrigger(ctx context.Context, trigger msgRef) {
	emoji := s.msgs.head(headFail)
	if emoji == "" {
		return
	}
	if err := s.rc.React(ctx, trigger.chOr(s.ch), trigger.id, emoji); err != nil {
		s.log.Warn("add failure reaction failed", "err", err)
	}
}

func (s *sink) onToolDone(call contracts.ToolCall) {
	if s.pv == nil || call.State != contracts.ToolCallFailed {
		return
	}
	s.pv.add(backend.Event{Kind: "tool_failed", Tool: call.Tool})
}

func (s *sink) onReply(ctx context.Context, incarnation string, body contracts.ReplyEvent) {
	ending := endingOf(s.msgs, body.Outcome)
	channel := s.ch
	s.turns.forgetPause(s.channelPauseKey())
	trigger, quiet := s.turns.closeTurn(s.turnSession(incarnation))
	if body.Outcome == "" && quiet {
		s.discardProgress(ctx, channel)
		s.markSilentDone(ctx, channel, trigger)
		return
	}
	s.postParts(ctx, channel, s.answer(ending, body.Text))
	s.finishProgress(body, ending)
	if ending.reaction == "" && s.tidyPing(ctx, channel) {
		return
	}
	s.swapAck(ctx, channel, ending.reaction)
}

func (s *sink) finishProgress(body contracts.ReplyEvent, ending turnEnding) {
	if s.pv == nil {
		return
	}
	if body.Cost > 0 {
		s.pv.add(backend.Event{Kind: "result", Cost: body.Cost})
	}
	s.pv.finish(ending)
	s.pv = nil
}

func (s *sink) turnSession(incarnation string) string {
	return s.rooms.speaking(s.ch, incarnation)
}

func (s *sink) discardProgress(ctx context.Context, channel string) {
	if s.pv == nil {
		return
	}
	card := s.pv.msgID
	s.pv = nil
	if card == "" {
		return
	}
	if err := s.rc.Delete(ctx, channel, card); err != nil {
		s.log.Warn("delete the progress card of a quiet turn failed", "err", err)
	}
}

func (s *sink) markSilentDone(ctx context.Context, channel string, trigger msgRef) {
	if trigger.id == "" {
		return
	}
	if s.acked == trigger {
		s.clearAck(ctx, channel)
	}
	emoji := s.msgs.head(headDone)
	if emoji == "" {
		return
	}
	if err := s.rc.React(ctx, trigger.chOr(channel), trigger.id, emoji); err != nil {
		s.log.Warn("add silent turn reaction failed", "err", err)
	}
}

func (s *sink) postParts(ctx context.Context, channelID, text string) {
	for _, part := range chunkText(text, s.rc.TextLimit(channelID)) {
		if err := s.rc.Post(ctx, channelID, part); err != nil {
			s.log.Warn("post message part failed", "err", err)
		}
	}
}

func (s *sink) tidyPing(ctx context.Context, channelID string) bool {
	if !s.tidy || s.acked.id == "" || s.acked.chOr(channelID) != channelID {
		return false
	}
	if s.owner == "" || s.acked.author != s.owner {
		return false
	}
	if err := s.rc.Delete(ctx, channelID, s.acked.id); err != nil {
		s.log.Warn("delete the opening ping failed", "err", err)
		return false
	}
	s.acked = msgRef{}
	return true
}

func (s *sink) answer(ending turnEnding, text string) string {
	if text != "" {
		return s.mention(withEmoji(s.msgs.head(ending.prefix), text))
	}
	if !ending.announce {
		return ""
	}
	return s.mention(withEmoji(s.msgs.head(ending.summary), ending.label))
}

func (s *sink) mention(text string) string {
	if s.owner == "" {
		return text
	}
	return "<@" + s.owner + "> " + text
}

func (s *sink) swapAck(ctx context.Context, channel string, reaction headKey) {
	if s.acked.id == "" {
		return
	}
	acked := s.acked
	s.clearAck(ctx, channel)
	if reaction == "" {
		return
	}
	emoji := s.msgs.head(reaction)
	if emoji == "" {
		return
	}
	if err := s.rc.React(ctx, channel, acked.id, emoji); err != nil {
		s.log.Warn("add outcome reaction failed", "err", err)
	}
}

func (s *sink) clearAck(ctx context.Context, channelID string) {
	if s.acked.id == "" {
		return
	}
	if err := s.rc.Unreact(ctx, s.acked.chOr(channelID), s.acked.id, s.msgs.head(headAck)); err != nil {
		s.log.Warn("remove ack reaction failed", "err", err)
	}
	s.acked = msgRef{}
}

func (m msgRef) chOr(def string) string {
	if m.ch == "" {
		return def
	}
	return m.ch
}

func toolEvent(text string) backend.Event {
	name, detail, _ := strings.Cut(strings.TrimSpace(text), " ")
	return backend.Event{Kind: "tool", Tool: name, Detail: strings.TrimSpace(detail)}
}

func chunkText(text string, limit int) []string {
	var out []string
	runes := []rune(text)
	for len(runes) > limit {
		cut := limit
		for index := limit - 1; index > limit/2; index-- {
			if runes[index] == '\n' {
				cut = index
				break
			}
		}
		cut = escapeSafeCut(runes, cut)
		out = append(out, string(runes[:cut]))
		runes = runes[cut:]
		if len(runes) > 0 && runes[0] == '\n' {
			runes = runes[1:]
		}
	}
	if len(runes) > 0 {
		out = append(out, string(runes))
	}
	return out
}

func escapeSafeCut(runes []rune, cut int) int {
	for cut > 1 && followsOddBackslashes(runes[:cut]) {
		cut--
	}
	return cut
}

func followsOddBackslashes(runes []rune) bool {
	count := 0
	for i := len(runes) - 1; i >= 0 && runes[i] == '\\'; i-- {
		count++
	}
	return count%2 == 1
}
