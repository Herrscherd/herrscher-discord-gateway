package discord

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/gateway"
)

func testSessionNames(incarnation string) string {
	return map[string]string{"inc1": "s1", "inc2": "s2"}[incarnation]
}

type idRender struct {
	*fakeRender

	ids         []string
	emojis      []string
	unreactedID []string
}

func (r *idRender) React(ctx context.Context, ch, id, emoji string) error {
	r.ids = append(r.ids, id)
	r.emojis = append(r.emojis, emoji)
	return r.fakeRender.React(ctx, ch, id, emoji)
}

func (r *idRender) Unreact(ctx context.Context, ch, id, emoji string) error {
	r.unreactedID = append(r.unreactedID, id)
	return r.fakeRender.Unreact(ctx, ch, id, emoji)
}

func (r *idRender) reactedOn(emoji string) []string {
	var ids []string
	for i, e := range r.emojis {
		if e == emoji {
			ids = append(ids, r.ids[i])
		}
	}
	return ids
}

func quietSink(r renderClient) *sink {
	s := newSink(testWiring(r), newTurnBook(), "c1", staticLevel(levelSilent))
	s.rooms.nameOf = testSessionNames
	return s
}

func sessionReply(incarnation, text string) contracts.Event {
	return contracts.Event{SessionIncarnation: incarnation, Body: contracts.ReplyEvent{Text: text}}
}

func replyWithOutcome(incarnation, text string, outcome contracts.TurnOutcome) contracts.Event {
	return contracts.Event{SessionIncarnation: incarnation, Body: contracts.ReplyEvent{Text: text, Outcome: outcome}}
}

func pendingOf(id string) msgRef {
	return msgRef{ch: "c1", id: id, author: "u1"}
}

func humanOf(id string) contracts.Event {
	return contracts.Event{SessionIncarnation: "inc1", Body: contracts.HumanEvent{Who: "alice", Text: "text " + id, MessageID: id}}
}

func startTurnOn(s *sink, trigger msgRef) {
	s.turns.queueTrigger("s1", trigger)
	s.handle(contracts.Event{SessionIncarnation: "inc1", Body: contracts.HumanEvent{Who: "alice", Text: "text " + trigger.id, MessageID: trigger.id}})
}

func TestQuietTurnPostsNoReply(t *testing.T) {
	f := &fakeRender{}
	s := quietSink(f)
	s.turns.startTurn("s1", "")
	s.turns.silence("s1")
	s.handle(sessionReply("inc1", "réponse secrète"))

	if len(f.posts) != 0 {
		t.Fatalf("posts = %v, want the reply not posted in a quiet turn", f.posts)
	}
}

func TestQuietTurnReactsOnTheTriggeringMessage(t *testing.T) {
	f := &fakeRender{}
	r := &idRender{fakeRender: f}
	s := quietSink(r)
	startTurnOn(s, pendingOf("m1"))
	s.turns.silence("s1")
	s.handle(sessionReply("inc1", "réponse"))

	if got := r.reactedOn(testMessages().head(headDone)); !slices.Equal(got, []string{"m1"}) {
		t.Fatalf("done reactions on %v, want the done reaction on the triggering message m1", got)
	}
}

func TestQuietTurnReplacesTheAckWithTheDoneReaction(t *testing.T) {
	f := &fakeRender{}
	s := quietSink(f)
	s.ack(context.Background(), "c1", "m1", "u1")
	startTurnOn(s, pendingOf("m1"))
	s.turns.silence("s1")
	s.handle(sessionReply("inc1", "réponse"))

	if len(f.unreacted) != 1 {
		t.Fatalf("unreacted = %v, want the ack cleared", f.unreacted)
	}
	if len(f.reacted) != 2 || f.reacted[1] != testMessages().head(headDone) {
		t.Fatalf("reacted = %v, want the ack then the done reaction", f.reacted)
	}
	if len(f.posts) != 0 {
		t.Fatalf("posts = %v, want nothing posted", f.posts)
	}
}

func TestQueuedMessageDoesNotStealTheQuietTurnTrigger(t *testing.T) {
	f := &fakeRender{}
	r := &idRender{fakeRender: f}
	s := quietSink(r)
	ctx := context.Background()
	startTurnOn(s, pendingOf("m1"))
	s.turns.silence("s1")
	s.turns.queueTrigger("s1", pendingOf("m2"))
	s.ack(ctx, "c1", "m2", "u1")
	s.handle(sessionReply("inc1", "x"))

	if got := r.reactedOn(testMessages().head(headDone)); !slices.Equal(got, []string{"m1"}) {
		t.Fatalf("done reactions on %v, want the done reaction on the triggering message m1 only", got)
	}
	if len(f.unreacted) != 1 {
		t.Fatalf("unreacted = %v, want only the m1 ack cleared when m2 takes the ack", f.unreacted)
	}
	if s.acked.id != "m2" {
		t.Fatalf("acked = %+v, want m2 still acknowledged", s.acked)
	}
}

func TestQueuedTriggersStartTurnsInOrder(t *testing.T) {
	f := &fakeRender{}
	r := &idRender{fakeRender: f}
	s := quietSink(r)
	s.turns.queueTrigger("s1", pendingOf("m1"))
	s.turns.queueTrigger("s1", pendingOf("m2"))
	for _, id := range []string{"m1", "m2"} {
		s.handle(humanOf(id))
		s.turns.silence("s1")
		s.handle(sessionReply("inc1", "silencieux"))
	}

	if got := r.reactedOn(testMessages().head(headDone)); !slices.Equal(got, []string{"m1", "m2"}) {
		t.Fatalf("done reactions on %v, want each quiet turn marked on its own trigger in order", got)
	}
}

func TestWithdrawnTriggerIsNotQueued(t *testing.T) {
	f := &fakeRender{}
	r := &idRender{fakeRender: f}
	s := quietSink(r)
	s.turns.queueTrigger("s1", pendingOf("m1"))
	s.turns.withdrawTrigger("s1", pendingOf("m1"))
	s.turns.queueTrigger("s1", pendingOf("m2"))
	s.handle(humanOf("m2"))
	s.turns.silence("s1")
	s.handle(sessionReply("inc1", "silencieux"))

	if got := r.reactedOn(testMessages().head(headDone)); !slices.Equal(got, []string{"m2"}) {
		t.Fatalf("done reactions on %v, want only m2, the withdrawn m1 not queued", got)
	}
}

func TestQuietFlagEndsWithItsTurn(t *testing.T) {
	f := &fakeRender{}
	s := quietSink(f)
	s.turns.startTurn("s1", "")
	s.turns.silence("s1")
	s.handle(sessionReply("inc1", "silencieux"))
	s.handle(sessionReply("inc1", "audible"))

	if len(f.posts) != 1 || f.posts[0] != "audible" {
		t.Fatalf("posts = %v, want only the next turn's reply posted", f.posts)
	}
}

func TestHumanEventOfAnotherSessionKeepsTheQuietFlag(t *testing.T) {
	f := &fakeRender{}
	s := quietSink(f)
	s.turns.startTurn("s1", "")
	s.turns.silence("s1")
	s.turns.queueTrigger("s2", pendingOf("m2"))
	s.handle(contracts.Event{SessionIncarnation: "inc2", Body: contracts.HumanEvent{}})
	s.handle(sessionReply("inc2", "autre"))
	s.handle(sessionReply("inc1", "secret"))

	if len(f.posts) != 1 || f.posts[0] != "autre" {
		t.Fatalf("posts = %v, want the other session's reply only", f.posts)
	}
}

func TestTurnStartKeepsTheQuietFlagAndQueuesTheNextTrigger(t *testing.T) {
	f := &fakeRender{}
	r := &idRender{fakeRender: f}
	s := quietSink(r)
	startTurnOn(s, pendingOf("m3"))
	s.turns.silence("s1")
	s.turns.queueTrigger("s1", pendingOf("m4"))
	s.handle(sessionReply("inc1", "secret"))

	if len(f.posts) != 0 {
		t.Fatalf("posts = %v, want the quiet turn kept quiet after a queued message", f.posts)
	}
	if got := r.reactedOn(testMessages().head(headDone)); !slices.Equal(got, []string{"m3"}) {
		t.Fatalf("done reactions on %v, want the done reaction on m3 only", got)
	}
}

func TestReplyWithoutIncarnationClosesTheOnlySessionsTurn(t *testing.T) {
	f := &fakeRender{}
	s := quietSink(f)
	s.rooms.boundTo = func(string) []string { return []string{"s1"} }
	s.turns.startTurn("s1", "")
	s.turns.silence("s1")
	s.handle(contracts.Event{Body: contracts.ReplyEvent{Text: "secret"}})
	s.handle(contracts.Event{Body: contracts.ReplyEvent{Text: "audible"}})

	if len(f.posts) != 1 || f.posts[0] != "audible" {
		t.Fatalf("posts = %v, want the quiet turn closed by the only bound session", f.posts)
	}
}

func TestReplyWithoutIncarnationWithTwoSessionsClosesNoTurn(t *testing.T) {
	f := &fakeRender{}
	s := quietSink(f)
	s.rooms.boundTo = func(string) []string { return []string{"s1", "s2"} }
	s.turns.startTurn("s1", "")
	s.turns.silence("s1")
	s.handle(contracts.Event{Body: contracts.ReplyEvent{Text: "ambigu"}})

	if len(f.posts) != 1 || f.posts[0] != "ambigu" {
		t.Fatalf("posts = %v, want the ambiguous reply posted", f.posts)
	}
	if _, quiet := s.turns.closeTurn("s1"); !quiet {
		t.Fatal("the quiet turn of s1 was closed by a reply of two sessions")
	}
}

func TestAbandonedWithoutIncarnationClosesTheOnlySessionsTurn(t *testing.T) {
	f := &fakeRender{}
	s := quietSink(f)
	s.rooms.boundTo = func(string) []string { return []string{"s1"} }
	s.turns.queueTrigger("s1", pendingOf("m1"))
	s.turns.startTurn("s1", "m1")
	s.turns.silence("s1")
	s.handle(contracts.Event{Body: contracts.AbandonedEvent{MessageID: "m1"}})

	if _, quiet := s.turns.closeTurn("s1"); quiet {
		t.Fatal("the quiet turn survived an abandoned turn of the only bound session")
	}
}

func TestAbandonedWithoutIncarnationWithTwoSessionsClosesNoTurn(t *testing.T) {
	f := &fakeRender{}
	s := quietSink(f)
	s.rooms.boundTo = func(string) []string { return []string{"s1", "s2"} }
	s.turns.queueTrigger("s1", pendingOf("m1"))
	s.turns.startTurn("s1", "m1")
	s.turns.silence("s1")
	s.handle(contracts.Event{Body: contracts.AbandonedEvent{MessageID: "m1"}})

	if _, quiet := s.turns.closeTurn("s1"); !quiet {
		t.Fatal("an abandoned turn with two bound sessions closed the quiet turn of s1")
	}
}

func TestTurnQuietVerbSilencesTheSessionsTurn(t *testing.T) {
	f := &fakeRender{}
	g := dmGateway(&fakeClient{}, &fakeDMOpener{})
	withSessions(g, f, contracts.SessionInfo{Name: "s1", ChannelID: "c1"})
	g.sinks.turns.startTurn("s1", "")

	if _, err := g.silenceTurn(withPrincipal("session:s1"), command.Input{}); err != nil {
		t.Fatalf("silenceTurn: %v", err)
	}
	if _, quiet := g.sinks.turns.closeTurn("s1"); !quiet {
		t.Fatal("the session's turn is not quiet after turn quiet")
	}
}

func TestTurnQuietRefusesWithoutASession(t *testing.T) {
	f := &fakeRender{}
	g := dmGateway(&fakeClient{}, &fakeDMOpener{})
	withSessions(g, f, contracts.SessionInfo{Name: "s1", ChannelID: "c1"})

	_, err := g.silenceTurn(withPrincipal("local"), command.Input{})
	if !errors.Is(err, contracts.ErrAccessRefused) {
		t.Fatalf("err = %v, want a refusal for a caller that is not a session", err)
	}
	if !strings.Contains(err.Error(), g.msgs.say("discord.turn.quiet_refused", nil)) {
		t.Fatalf("err = %v, want the dedicated turn quiet refusal", err)
	}
	if _, quiet := g.sinks.turns.closeTurn("s1"); quiet {
		t.Fatal("a refused call silenced the session")
	}
}

func TestQuietTurnThroughTheRouterIsSilencedForItsSessionOnly(t *testing.T) {
	r, ctrl, _, f := newTestRouterRendering(t)
	ctrl.live["ch-c1"] = true
	ctrl.sessions = []contracts.SessionInfo{{Name: "ch-c1", Incarnation: "inc1", ChannelID: "c1"}}
	if err := r.binds.Bind("c1", "ch-c1"); err != nil {
		t.Fatal(err)
	}
	g := dmGateway(&fakeClient{}, &fakeDMOpener{})
	g.slash = &slash{binds: r.binds, ctrl: ctrl}
	g.sinks = r.sinks
	r.sinks.rooms.nameOf = g.sessionNameOf

	r.onMessage(context.Background(), ownerPing("fais vite"))
	r.sinks.at("c1").handle(contracts.Event{SessionIncarnation: "inc1", Body: contracts.HumanEvent{}})
	if _, err := g.silenceTurn(withPrincipal("session:ch-c1"), command.Input{}); err != nil {
		t.Fatalf("silenceTurn: %v", err)
	}
	r.sinks.at("c1").handle(sessionReply("inc1", "réponse muette"))

	if len(f.posts) != 0 {
		t.Fatalf("posts = %v, want the routed turn's reply kept quiet", f.posts)
	}
}

func TestQuietTurnDeletesItsProgressCardWithoutSummary(t *testing.T) {
	f := &fakeRender{}
	s := newSink(testWiring(f), newTurnBook(), "c1", staticLevel(levelActions))
	s.rooms.nameOf = testSessionNames
	s.handle(humanOf("m1"))
	s.turns.silence("s1")
	s.handle(contracts.Event{Body: contracts.StatusTextEvent{Text: "Read main.go"}})
	s.handle(sessionReply("inc1", "secret"))

	if len(f.posts) != 0 {
		t.Fatalf("posts = %v, want nothing posted on a quiet turn", f.posts)
	}
	if len(f.upserts) != 1 {
		t.Fatalf("upserts = %v, want only the live progress card and no final summary", f.upserts)
	}
	if len(f.deleted) != 1 || f.deleted[0].id != f.statusID {
		t.Fatalf("deleted = %v, want the progress card %q removed", f.deleted, f.statusID)
	}
}

func TestQuietTurnFailureKeepsItsProgressCard(t *testing.T) {
	f := &fakeRender{}
	s := newSink(testWiring(f), newTurnBook(), "c1", staticLevel(levelActions))
	s.rooms.nameOf = testSessionNames
	s.handle(humanOf("m1"))
	s.turns.silence("s1")
	s.handle(contracts.Event{Body: contracts.StatusTextEvent{Text: "Read main.go"}})
	s.handle(replyWithOutcome("inc1", "boom", contracts.TurnFailed))

	if len(f.deleted) != 0 {
		t.Fatalf("deleted = %v, want the progress card of a failed turn kept", f.deleted)
	}
	if len(f.posts) == 0 {
		t.Fatal("nothing posted, the failure must always be shown")
	}
}

func TestQuietTurnStillShowsErrors(t *testing.T) {
	for _, outcome := range []contracts.TurnOutcome{contracts.TurnFailed, contracts.TurnInterrupted} {
		f := &fakeRender{}
		s := quietSink(f)
		s.turns.startTurn("s1", "")
		s.turns.silence("s1")
		s.handle(replyWithOutcome("inc1", "boom", outcome))

		if len(f.posts) == 0 {
			t.Fatalf("outcome %q: nothing posted, the error must always be shown", outcome)
		}
	}
}

func TestTurnQuietVerbDeclaresWriteLevel(t *testing.T) {
	g := dmGateway(&fakeClient{}, &fakeDMOpener{})
	if cmd := cmdNamed(t, g, "turn", "quiet"); cmd.Facts().Effect.Level() != contracts.LevelWrite {
		t.Fatalf("turn quiet level = %v, want write", cmd.Facts().Effect.Level())
	}
}

func abandonedOf(id string) contracts.Event {
	return contracts.Event{SessionIncarnation: "inc1", Body: contracts.AbandonedEvent{Who: "alice", Text: "text " + id, MessageID: id}}
}

func TestAckGoesOnTheDequeuedTriggerNotTheLatestOne(t *testing.T) {
	f := &fakeRender{}
	r := &idRender{fakeRender: f}
	s := quietSink(r)
	s.turns.queueTrigger("s1", pendingOf("m1"))
	s.turns.queueTrigger("s1", pendingOf("m2"))
	s.handle(humanOf("m1"))

	if !slices.Equal(r.ids, []string{"m1"}) {
		t.Fatalf("reacted on %v, want the ack on the dequeued trigger m1 only", r.ids)
	}
}

func TestRefusedOrAbandonedTriggerDoesNotShiftTheQueue(t *testing.T) {
	cases := []struct {
		name   string
		refuse func(s *sink)
	}{
		{name: "budget refusal", refuse: func(s *sink) {
			s.turns.queueTrigger("s1", pendingOf("m1"))
			s.handle(contracts.Event{SessionIncarnation: "inc1", Body: contracts.PausedEvent{Reason: "budget"}})
		}},
		{name: "abandoned before its human", refuse: func(s *sink) {
			s.turns.queueTrigger("s1", pendingOf("m1"))
			s.handle(abandonedOf("m1"))
		}},
		{name: "interrupted while open", refuse: func(s *sink) {
			s.turns.queueTrigger("s1", pendingOf("m1"))
			s.handle(humanOf("m1"))
			s.handle(abandonedOf("m1"))
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := &fakeRender{}
			r := &idRender{fakeRender: f}
			s := quietSink(r)
			tc.refuse(s)
			s.turns.queueTrigger("s1", pendingOf("m2"))
			s.handle(humanOf("m2"))
			s.handle(sessionReply("inc1", "réponse"))

			if !slices.Contains(r.reactedOn(englishHead(headAck)), "m2") {
				t.Fatalf("reacted on %v, want the ack on m2 once m1 is refused", r.ids)
			}
			if !slices.Contains(f.posts, "réponse") {
				t.Fatalf("posts = %v, want the answer to m2", f.posts)
			}
		})
	}
}

func TestAckReplacesThePreviousAckOnItsOwnMessage(t *testing.T) {
	f := &fakeRender{}
	r := &idRender{fakeRender: f}
	s := quietSink(r)
	ctx := context.Background()
	s.ack(ctx, "c1", "m1", "u1")
	s.ack(ctx, "c1", "m2", "u1")

	if !slices.Equal(r.ids, []string{"m1", "m2"}) {
		t.Fatalf("reacted on %v, want the ack on m2 after m1", r.ids)
	}
	if !slices.Equal(r.unreactedID, []string{"m1"}) {
		t.Fatalf("unreacted on %v, want the m1 ack cleared before m2 is acknowledged", r.unreactedID)
	}
}

type orderingCtrl struct {
	*fakeCtrl

	sent []string
}

func (c *orderingCtrl) Send(ctx context.Context, name string, in gateway.Inbound) error {
	runtime.Gosched()
	c.sent = append(c.sent, string(in.MessageID))
	return c.fakeCtrl.Send(ctx, name, in)
}

func TestConcurrentSendsQueueTriggersInTheOrderTheySend(t *testing.T) {
	r, ctrl, _, _ := newTestRouterRendering(t)
	ctrl.live["ch-c1"] = true
	ctrl.sessions = []contracts.SessionInfo{{Name: "ch-c1", Incarnation: "inc1", ChannelID: "c1"}}
	if err := r.binds.Bind("c1", "ch-c1"); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	order := &orderingCtrl{fakeCtrl: ctrl}
	var wg sync.WaitGroup
	for i := range 20 {
		trigger := msgRef{ch: "c1", id: fmt.Sprintf("m%d", i), author: "u1"}
		inbound := gateway.Inbound{Author: "alice", Text: fmt.Sprintf("t%d", i), MessageID: contracts.MessageID(trigger.id)}
		wg.Go(func() {
			if err := r.sendTriggered(ctx, order, "ch-c1", trigger, inbound); err != nil {
				t.Errorf("sendTriggered: %v", err)
			}
		})
	}
	wg.Wait()

	var queued []string
	for _, trigger := range r.sinks.turns.sessions["ch-c1"].queued {
		queued = append(queued, trigger.id)
	}
	if !slices.Equal(queued, order.sent) {
		t.Fatalf("queued %v, want the order of the sends %v", queued, order.sent)
	}
}

func TestTurnQuietIsRefusedOutsideAnOpenTurn(t *testing.T) {
	f := &fakeRender{}
	g := dmGateway(&fakeClient{}, &fakeDMOpener{})
	withSessions(g, f, contracts.SessionInfo{Name: "s1", ChannelID: "c1"})

	_, err := g.silenceTurn(withPrincipal("session:s1"), command.Input{})
	requireRefused(t, err)
	if !strings.Contains(err.Error(), g.msgs.say("discord.turn.quiet_refused", nil)) {
		t.Fatalf("err = %v, want the quiet refusal text", err)
	}
}

func TestTurnQuietFlagNeverCarriesIntoTheNextTurn(t *testing.T) {
	f := &fakeRender{}
	g := dmGateway(&fakeClient{}, &fakeDMOpener{})
	withSessions(g, f, contracts.SessionInfo{Name: "s1", ChannelID: "c1"})
	turns := g.sinks.turns
	ctx := withPrincipal("session:s1")

	turns.startTurn("s1", "")
	if _, err := g.silenceTurn(ctx, command.Input{}); err != nil {
		t.Fatalf("silenceTurn: %v", err)
	}
	turns.closeTurn("s1")
	_, err := g.silenceTurn(ctx, command.Input{})
	requireRefused(t, err)

	turns.startTurn("s1", "")
	if _, quiet := turns.closeTurn("s1"); quiet {
		t.Fatal("the quiet flag of the ended turn was carried into the next turn")
	}
}

func TestAStaleDMReleaseLeavesTheNextTurnBudgetAlone(t *testing.T) {
	book := newTurnBook()
	book.startTurn("s1", "")
	stale, err := book.reserveDM("s1", "u1")
	if err != nil {
		t.Fatalf("reserveDM: %v", err)
	}
	book.closeTurn("s1")
	book.startTurn("s1", "")
	if _, err := book.reserveDM("s1", "u1"); err != nil {
		t.Fatalf("reserveDM in the next turn: %v", err)
	}
	book.releaseDM("s1", "u1", stale)
	if _, err := book.reserveDM("s1", "u1"); !errors.Is(err, errDMRecipientLimit) {
		t.Fatalf("reserveDM after a stale release = %v, want the recipient limit kept", err)
	}
}
