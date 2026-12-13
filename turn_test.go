package discord

import (
	"context"
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func silentSink(f *fakeRender) *sink {
	return newSink(testRun(), f, "c1", staticLevel(levelSilent), "", false, testMessages(), testLog())
}

func TestQuietTurnPostsNoReply(t *testing.T) {
	f := &fakeRender{}
	s := silentSink(f)
	ctx := context.Background()
	s.noteUser(ctx, "c1", "m1", "u1")
	s.turn.silence()
	s.handle(contracts.Event{T: "reply", Done: true, Text: "réponse secrète"})

	if len(f.posts) != 0 {
		t.Fatalf("posts = %v, want the reply not posted in a quiet turn", f.posts)
	}
}

func TestQuietTurnReactsOnTheTriggeringMessage(t *testing.T) {
	f := &fakeRender{}
	s := silentSink(f)
	ctx := context.Background()
	s.noteUser(ctx, "c1", "m1", "u1")
	s.turn.silence()
	s.handle(contracts.Event{T: "reply", Done: true, Text: "réponse"})

	done := testMessages().head(headDone)
	if len(f.reacted) != 1 || f.reacted[0] != done {
		t.Fatalf("reacted = %v, want the done reaction %q on the triggering message", f.reacted, done)
	}
}

func TestQuietTurnReplacesTheAckWithTheDoneReaction(t *testing.T) {
	f := &fakeRender{}
	s := silentSink(f)
	ctx := context.Background()
	s.ack(ctx, "c1", "m1", "u1")
	s.turn.silence()
	s.handle(contracts.Event{T: "reply", Done: true, Text: "réponse"})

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

func TestQuietFlagResetsAtTurnEnd(t *testing.T) {
	f := &fakeRender{}
	s := silentSink(f)
	ctx := context.Background()
	s.noteUser(ctx, "c1", "m1", "u1")
	s.turn.silence()
	s.handle(contracts.Event{T: "reply", Done: true, Text: "silencieux"})

	if s.turn.silenced() {
		t.Fatal("the quiet flag survived the end of the turn")
	}
	s.handle(contracts.Event{T: "reply", Done: true, Text: "audible"})
	if len(f.posts) != 1 || f.posts[0] != "audible" {
		t.Fatalf("posts = %v, want the next turn's reply posted", f.posts)
	}
}

func TestQuietFlagResetsOnAbandonedTurn(t *testing.T) {
	f := &fakeRender{}
	s := silentSink(f)
	s.turn.silence()
	s.handle(contracts.Event{T: "abandoned"})

	if s.turn.silenced() {
		t.Fatal("the quiet flag survived an abandoned turn")
	}
}

func TestQuietTurnStillShowsErrors(t *testing.T) {
	for _, outcome := range []contracts.TurnOutcome{contracts.TurnFailed, contracts.TurnInterrupted} {
		f := &fakeRender{}
		s := silentSink(f)
		s.turn.silence()
		s.handle(contracts.Event{T: "reply", Done: true, Outcome: outcome, Text: "boom"})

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
	if !g.sinks.at("c1").turn.silenced() {
		t.Fatal("the session's conversation is not quiet after turn quiet")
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
	if g.sinks.at("c1").turn.silenced() {
		t.Fatal("a refused call silenced the conversation")
	}
}

func TestTurnQuietVerbDeclaresWriteLevel(t *testing.T) {
	g := dmGateway(&fakeClient{}, &fakeDMOpener{})
	if cmd := cmdNamed(t, g, "turn", "quiet"); cmd.Access.Level != contracts.LevelWrite {
		t.Fatalf("turn quiet level = %v, want write", cmd.Access.Level)
	}
}
