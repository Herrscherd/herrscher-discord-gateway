package discord

import (
	"context"
	"errors"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func testSessionNames(incarnation string) string {
	return map[string]string{"inc1": "s1", "inc2": "s2"}[incarnation]
}

type idRender struct {
	*fakeRender

	ids []string
}

func (r *idRender) React(ctx context.Context, ch, id, emoji string) error {
	r.ids = append(r.ids, id)
	return r.fakeRender.React(ctx, ch, id, emoji)
}

func quietSink(r renderClient) *sink {
	s := newSink(testRun(), r, "c1", staticLevel(levelSilent), "", false, testMessages(), testLog())
	s.nameOf = testSessionNames
	return s
}

func sessionReply(incarnation, text string) contracts.Event {
	return contracts.Event{T: "reply", Done: true, Text: text, SessionIncarnation: incarnation}
}

func startTurnOn(s *sink, trigger msgRef) {
	s.turns.queueTrigger("s1", trigger)
	s.handle(contracts.Event{T: "human", SessionIncarnation: "inc1"})
}

func TestQuietTurnPostsNoReply(t *testing.T) {
	f := &fakeRender{}
	s := quietSink(f)
	s.noteUser(context.Background(), "c1", "m1", "u1")
	s.turns.silence("s1")
	s.handle(sessionReply("inc1", "réponse secrète"))

	if len(f.posts) != 0 {
		t.Fatalf("posts = %v, want the reply not posted in a quiet turn", f.posts)
	}
}

func TestQuietTurnReactsOnTheTriggeringMessage(t *testing.T) {
	f := &fakeRender{}
	s := quietSink(f)
	startTurnOn(s, msgRef{ch: "c1", id: "m1", author: "u1"})
	s.turns.silence("s1")
	s.handle(sessionReply("inc1", "réponse"))

	done := testMessages().head(headDone)
	if len(f.reacted) != 1 || f.reacted[0] != done {
		t.Fatalf("reacted = %v, want the done reaction %q on the triggering message", f.reacted, done)
	}
}

func TestQuietTurnReplacesTheAckWithTheDoneReaction(t *testing.T) {
	f := &fakeRender{}
	s := quietSink(f)
	s.ack(context.Background(), "c1", "m1", "u1")
	startTurnOn(s, msgRef{ch: "c1", id: "m1", author: "u1"})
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
	startTurnOn(s, msgRef{ch: "c1", id: "m1", author: "u1"})
	s.turns.silence("s1")
	s.turns.queueTrigger("s1", msgRef{ch: "c1", id: "m2", author: "u1"})
	s.ack(ctx, "c1", "m2", "u1")
	s.handle(sessionReply("inc1", "x"))

	if len(r.ids) != 2 || r.ids[0] != "m2" || r.ids[1] != "m1" {
		t.Fatalf("reacted on %v, want the queued ack on m2 then the done reaction on m1", r.ids)
	}
	if r.reacted[1] != testMessages().head(headDone) {
		t.Fatalf("reacted = %v, want the done reaction on m1", r.reacted)
	}
	if len(f.unreacted) != 0 {
		t.Fatalf("unreacted = %v, want the ack of m2 kept", f.unreacted)
	}
	if s.acked.id != "m2" {
		t.Fatalf("acked = %+v, want m2 still acknowledged", s.acked)
	}
}

func TestQueuedTriggersStartTurnsInOrder(t *testing.T) {
	f := &fakeRender{}
	r := &idRender{fakeRender: f}
	s := quietSink(r)
	s.turns.queueTrigger("s1", msgRef{ch: "c1", id: "m1", author: "u1"})
	s.turns.queueTrigger("s1", msgRef{ch: "c1", id: "m2", author: "u1"})
	for range 2 {
		s.handle(contracts.Event{T: "human", SessionIncarnation: "inc1"})
		s.turns.silence("s1")
		s.handle(sessionReply("inc1", "silencieux"))
	}

	if len(r.ids) != 2 || r.ids[0] != "m1" || r.ids[1] != "m2" {
		t.Fatalf("reacted on %v, want each quiet turn marked on its own trigger in order", r.ids)
	}
}

func TestWithdrawnTriggerIsNotQueued(t *testing.T) {
	f := &fakeRender{}
	r := &idRender{fakeRender: f}
	s := quietSink(r)
	s.turns.queueTrigger("s1", msgRef{ch: "c1", id: "m1", author: "u1"})
	s.turns.withdrawTrigger("s1", msgRef{ch: "c1", id: "m1", author: "u1"})
	s.turns.queueTrigger("s1", msgRef{ch: "c1", id: "m2", author: "u1"})
	s.handle(contracts.Event{T: "human", SessionIncarnation: "inc1"})
	s.turns.silence("s1")
	s.handle(sessionReply("inc1", "silencieux"))

	if len(r.ids) != 1 || r.ids[0] != "m2" {
		t.Fatalf("reacted on %v, want only m2, the withdrawn m1 not queued", r.ids)
	}
}

func TestQuietFlagEndsWithItsTurn(t *testing.T) {
	f := &fakeRender{}
	s := quietSink(f)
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
	s.turns.silence("s1")
	s.turns.queueTrigger("s2", msgRef{ch: "c1", id: "m2", author: "u2"})
	s.handle(contracts.Event{T: "human", SessionIncarnation: "inc2"})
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
	startTurnOn(s, msgRef{ch: "c1", id: "m3", author: "u1"})
	s.turns.silence("s1")
	s.turns.queueTrigger("s1", msgRef{ch: "c1", id: "m4", author: "u1"})
	s.handle(sessionReply("inc1", "secret"))

	if len(f.posts) != 0 {
		t.Fatalf("posts = %v, want the quiet turn kept quiet after a queued message", f.posts)
	}
	if len(r.ids) != 1 || r.ids[0] != "m3" {
		t.Fatalf("reacted on %v, want the done reaction on m3 only", r.ids)
	}
}

func TestReplyWithoutIncarnationClosesTheOnlySessionsTurn(t *testing.T) {
	f := &fakeRender{}
	s := quietSink(f)
	s.sessionsIn = func(string) []string { return []string{"s1"} }
	s.turns.silence("s1")
	s.handle(contracts.Event{T: "reply", Done: true, Text: "secret"})
	s.handle(contracts.Event{T: "reply", Done: true, Text: "audible"})

	if len(f.posts) != 1 || f.posts[0] != "audible" {
		t.Fatalf("posts = %v, want the quiet turn closed by the only bound session", f.posts)
	}
}

func TestReplyWithoutIncarnationWithTwoSessionsClosesNoTurn(t *testing.T) {
	f := &fakeRender{}
	s := quietSink(f)
	s.sessionsIn = func(string) []string { return []string{"s1", "s2"} }
	s.turns.silence("s1")
	s.handle(contracts.Event{T: "reply", Done: true, Text: "ambigu"})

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
	s.sessionsIn = func(string) []string { return []string{"s1"} }
	s.turns.silence("s1")
	s.handle(contracts.Event{T: "abandoned"})

	if _, quiet := s.turns.closeTurn("s1"); quiet {
		t.Fatal("the quiet turn survived an abandoned turn of the only bound session")
	}
}

func TestAbandonedWithoutIncarnationWithTwoSessionsClosesNoTurn(t *testing.T) {
	f := &fakeRender{}
	s := quietSink(f)
	s.sessionsIn = func(string) []string { return []string{"s1", "s2"} }
	s.turns.silence("s1")
	s.handle(contracts.Event{T: "abandoned"})

	if _, quiet := s.turns.closeTurn("s1"); !quiet {
		t.Fatal("an abandoned turn with two bound sessions closed the quiet turn of s1")
	}
}

func TestTurnQuietVerbSilencesTheSessionsTurn(t *testing.T) {
	f := &fakeRender{}
	g := dmGateway(&fakeClient{}, &fakeDMOpener{})
	withSessions(g, f, contracts.SessionInfo{Name: "s1", ChannelID: "c1"})

	if _, err := g.silenceTurn(withPrincipal("session:s1"), contracts.Input{}); err != nil {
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

	_, err := g.silenceTurn(withPrincipal("local"), contracts.Input{})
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
	r.sinks.nameOf = g.sessionNameOf

	r.onMessage(context.Background(), ownerPing("fais vite"))
	r.sinks.at("c1").handle(contracts.Event{T: "human", SessionIncarnation: "inc1"})
	if _, err := g.silenceTurn(withPrincipal("session:ch-c1"), contracts.Input{}); err != nil {
		t.Fatalf("silenceTurn: %v", err)
	}
	r.sinks.at("c1").handle(sessionReply("inc1", "réponse muette"))

	if len(f.posts) != 0 {
		t.Fatalf("posts = %v, want the routed turn's reply kept quiet", f.posts)
	}
}

func TestQuietTurnDeletesItsProgressCardWithoutSummary(t *testing.T) {
	f := &fakeRender{}
	s := newSink(testRun(), f, "c1", staticLevel(levelActions), "", false, testMessages(), testLog())
	s.nameOf = testSessionNames
	ctx := context.Background()
	s.noteUser(ctx, "c1", "m1", "u1")
	s.turns.silence("s1")
	s.handle(contracts.Event{T: "human"})
	s.handle(contracts.Event{T: "status", Text: "Read main.go"})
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
	s := newSink(testRun(), f, "c1", staticLevel(levelActions), "", false, testMessages(), testLog())
	s.nameOf = testSessionNames
	ctx := context.Background()
	s.noteUser(ctx, "c1", "m1", "u1")
	s.turns.silence("s1")
	s.handle(contracts.Event{T: "human"})
	s.handle(contracts.Event{T: "status", Text: "Read main.go"})
	event := sessionReply("inc1", "boom")
	event.Outcome = contracts.TurnFailed
	s.handle(event)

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
		s.turns.silence("s1")
		event := sessionReply("inc1", "boom")
		event.Outcome = outcome
		s.handle(event)

		if len(f.posts) == 0 {
			t.Fatalf("outcome %q: nothing posted, the error must always be shown", outcome)
		}
	}
}

func TestTurnQuietVerbDeclaresWriteLevel(t *testing.T) {
	g := dmGateway(&fakeClient{}, &fakeDMOpener{})
	if cmd := cmdNamed(t, g, "turn", "quiet"); cmd.Access.Level != contracts.LevelWrite {
		t.Fatalf("turn quiet level = %v, want write", cmd.Access.Level)
	}
}
