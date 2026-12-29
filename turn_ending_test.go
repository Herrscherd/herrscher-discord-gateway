package discord

import (
	"slices"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func turnWithReply(outcome contracts.TurnOutcome, text string) *fakeRender {
	f := &fakeRender{channel: "c1"}
	s := newTestSink(f)
	s.handle(armTurn(s, msgRef{ch: "c1", id: "u1", author: "42"}))
	s.handle(contracts.Event{Body: contracts.StatusTextEvent{Text: "Read envfile.go"}})
	s.handle(contracts.Event{Body: contracts.ReplyEvent{Text: text, Outcome: outcome}})
	return f
}

func TestTurnWithoutOutcomeEndsAsASuccess(t *testing.T) {
	f := turnWithReply("", "done")

	if want := []string{"done"}; !slices.Equal(f.posts, want) {
		t.Fatalf("posts = %v, want %v", f.posts, want)
	}
	if want := []string{englishHead(headAck)}; !slices.Equal(f.reacted, want) {
		t.Fatalf("reacted = %v, want only the ack %v", f.reacted, want)
	}
	if want := []string{englishHead(headAck)}; !slices.Equal(f.unreacted, want) {
		t.Fatalf("unreacted = %v, want the ack cleared %v", f.unreacted, want)
	}
	if last := lastStatus(t, f); !strings.HasPrefix(last, englishHead(headDone)+" ") {
		t.Fatalf("final status = %q, want the done summary", last)
	}
}

func TestFailedTurnEndsWithAFailureReaction(t *testing.T) {
	f := turnWithReply(contracts.TurnFailed, "the backend failed")

	if want := []string{englishHead(headFail) + " the backend failed"}; !slices.Equal(f.posts, want) {
		t.Fatalf("posts = %v, want %v", f.posts, want)
	}
	if want := []string{englishHead(headAck), englishHead(headFail)}; !slices.Equal(f.reacted, want) {
		t.Fatalf("reacted = %v, want %v", f.reacted, want)
	}
	if want := []string{englishHead(headAck)}; !slices.Equal(f.unreacted, want) {
		t.Fatalf("unreacted = %v, want the ack cleared %v", f.unreacted, want)
	}
	if last := lastStatus(t, f); !strings.HasPrefix(last, englishHead(headFail)+" ") {
		t.Fatalf("final status = %q, want the failure head on the summary", last)
	}
}

func TestInterruptedTurnEndsWithAStopReactionAndNoReply(t *testing.T) {
	f := turnWithReply(contracts.TurnInterrupted, "")

	if len(f.posts) != 0 {
		t.Fatalf("posts = %v, want none: the stop confirmation is already the reply", f.posts)
	}
	if want := []string{englishHead(headAck), englishHead(headStop)}; !slices.Equal(f.reacted, want) {
		t.Fatalf("reacted = %v, want %v", f.reacted, want)
	}
	if want := []string{englishHead(headAck)}; !slices.Equal(f.unreacted, want) {
		t.Fatalf("unreacted = %v, want the ack cleared %v", f.unreacted, want)
	}
	if last := lastStatus(t, f); !strings.HasPrefix(last, englishHead(headStop)+" ") {
		t.Fatalf("final status = %q, want the stop head on the summary", last)
	}
}

func toolDoneTurn(t *testing.T, state contracts.ToolCallState) string {
	t.Helper()
	f := &fakeRender{channel: "c1"}
	s := newTestSink(f)
	s.handle(contracts.Event{Body: contracts.HumanEvent{}})
	s.handle(contracts.Event{Body: contracts.StatusToolEvent{Text: "Bash ls", ToolCall: contracts.ToolCall{ID: "t1", Tool: "Bash", State: contracts.ToolCallStarted}}})
	s.handle(contracts.Event{Body: contracts.ToolDoneEvent{ToolCall: contracts.ToolCall{ID: "t1", Tool: "Bash", State: state}}})
	s.handle(contracts.Event{Body: contracts.AbandonedEvent{}})
	return lastStatus(t, f)
}

func TestFailedToolCallIsShownAsALine(t *testing.T) {
	last := toolDoneTurn(t, contracts.ToolCallFailed)

	if !strings.Contains(last, englishHead(headFail)+" Bash") {
		t.Fatalf("status = %q, want a failed line for Bash", last)
	}
}

func TestSucceededToolCallAddsNoLine(t *testing.T) {
	last := toolDoneTurn(t, contracts.ToolCallSucceeded)

	if strings.Contains(last, englishHead(headFail)) {
		t.Fatalf("status = %q, want no failed line for a call that succeeded", last)
	}
	if n := strings.Count(last, "Bash"); n != 1 {
		t.Fatalf("status = %q, want the call once (its start line), got %d", last, n)
	}
}

func tidyTurn(outcome contracts.TurnOutcome, text string) *fakeRender {
	f := &fakeRender{channel: "c1"}
	wiring := testWiring(f)
	wiring.owner, wiring.tidy = "42", true
	s := newSink(wiring, newTurnBook(), "c1", staticLevel(levelSilent))
	s.rooms.nameOf = testSessionNames
	s.handle(armTurn(s, msgRef{ch: "c1", id: "u1", author: "42"}))
	s.handle(contracts.Event{Body: contracts.ReplyEvent{Text: text, Outcome: outcome}})
	return f
}

func TestFailedAndInterruptedTurnsKeepTheOpeningPing(t *testing.T) {
	cases := []struct {
		name     string
		outcome  contracts.TurnOutcome
		text     string
		reaction headKey
	}{
		{name: "failed", outcome: contracts.TurnFailed, text: "the backend failed", reaction: headFail},
		{name: "interrupted", outcome: contracts.TurnInterrupted, text: "", reaction: headStop},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := tidyTurn(tc.outcome, tc.text)

			if len(f.deleted) != 0 {
				t.Fatalf("deleted = %v, want the opening ping kept", f.deleted)
			}
			if want := []string{englishHead(headAck), englishHead(tc.reaction)}; !slices.Equal(f.reacted, want) {
				t.Fatalf("reacted = %v, want %v", f.reacted, want)
			}
		})
	}
}

func TestSucceededTurnDeletesTheOpeningPing(t *testing.T) {
	f := tidyTurn("", "done")

	if want := []msgRef{{ch: "c1", id: "u1"}}; !slices.Equal(f.deleted, want) {
		t.Fatalf("deleted = %v, want the opening ping %v", f.deleted, want)
	}
	if want := []string{englishHead(headAck)}; !slices.Equal(f.reacted, want) {
		t.Fatalf("reacted = %v, want only the ack %v", f.reacted, want)
	}
}

func TestFailedToolCallErrorTextNeverReachesDiscord(t *testing.T) {
	const secret = "token sk-fixture-7f3a9c"
	f := &fakeRender{channel: "c1"}
	s := newTestSink(f)
	s.handle(contracts.Event{Body: contracts.HumanEvent{}})
	s.handle(contracts.Event{Body: contracts.StatusToolEvent{Text: "Bash ls", ToolCall: contracts.ToolCall{ID: "t1", Tool: "Bash", State: contracts.ToolCallStarted}}})
	s.handle(contracts.Event{Body: contracts.ToolDoneEvent{ToolCall: contracts.ToolCall{ID: "t1", Tool: "Bash", State: contracts.ToolCallFailed, Error: secret}}})
	s.handle(contracts.Event{Body: contracts.AbandonedEvent{}})

	last := lastStatus(t, f)
	if !slices.Contains(strings.Split(last, "\n"), englishHead(headFail)+" Bash") {
		t.Fatalf("status = %q, want the failed line exactly %q", last, englishHead(headFail)+" Bash")
	}
	for _, sent := range slices.Concat(f.upserts, f.posts, f.reacted, f.unreacted) {
		if strings.Contains(sent, secret) {
			t.Fatalf("sent %q, the tool error text must never reach Discord", sent)
		}
	}
}

func lastStatus(t *testing.T, f *fakeRender) string {
	t.Helper()
	if len(f.upserts) == 0 {
		t.Fatal("no status was posted")
	}
	return f.upserts[len(f.upserts)-1]
}
