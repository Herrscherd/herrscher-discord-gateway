package discord

import (
	"context"
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func testSessionNames(incarnation string) string {
	return map[string]string{"inc1": "s1", "inc2": "s2"}[incarnation]
}

func quietSink(f *fakeRender) *sink {
	s := newSink(testRun(), f, "c1", staticLevel(levelSilent), "", false, testMessages(), testLog())
	s.nameOf = testSessionNames
	return s
}

func sessionReply(incarnation, text string) contracts.Event {
	return contracts.Event{T: "reply", Done: true, Text: text, SessionIncarnation: incarnation}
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
	ctx := context.Background()
	s.noteUser(ctx, "c1", "m1", "u1")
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
	ctx := context.Background()
	s.ack(ctx, "c1", "m1", "u1")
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
	s.turns.markTrigger("s2", msgRef{ch: "c1", id: "m2", author: "u2"})
	s.handle(contracts.Event{T: "human"})
	s.handle(sessionReply("inc2", "autre"))
	s.handle(sessionReply("inc1", "secret"))

	if len(f.posts) != 1 || f.posts[0] != "autre" {
		t.Fatalf("posts = %v, want the other session's reply only", f.posts)
	}
}

func TestTurnStartKeepsTheQuietFlag(t *testing.T) {
	f := &fakeRender{}
	s := quietSink(f)
	s.turns.silence("s1")
	s.turns.markTrigger("s1", msgRef{ch: "c1", id: "m3", author: "u1"})
	s.handle(sessionReply("inc1", "secret"))

	if len(f.posts) != 0 {
		t.Fatalf("posts = %v, want the quiet turn kept quiet after its start", f.posts)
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

func TestTurnQuietVerbDeclaresWriteLevel(t *testing.T) {
	g := dmGateway(&fakeClient{}, &fakeDMOpener{})
	if cmd := cmdNamed(t, g, "turn", "quiet"); cmd.Access.Level != contracts.LevelWrite {
		t.Fatalf("turn quiet level = %v, want write", cmd.Access.Level)
	}
}
