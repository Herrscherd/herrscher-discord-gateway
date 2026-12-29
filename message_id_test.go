package discord

import (
	"slices"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func humanWithID(id, text string) contracts.Event {
	return contracts.Event{SessionIncarnation: "inc1", Body: contracts.HumanEvent{Who: "alice", Text: text, MessageID: id}}
}

func TestIdenticalMessagesFromOneAuthorDoNotGetConfused(t *testing.T) {
	f := &fakeRender{}
	r := &idRender{fakeRender: f}
	s := quietSink(r)
	s.turns.queueTrigger("s1", msgRef{ch: "c1", id: "m1", author: "u1"})
	s.turns.queueTrigger("s1", msgRef{ch: "c1", id: "m2", author: "u1"})

	s.handle(humanWithID("m2", "même texte"))

	if got := r.reactedOn(englishHead(headAck)); !slices.Equal(got, []string{"m2"}) {
		t.Fatalf("ack reactions on %v, want the ack on m2, the message the human event names", got)
	}
}

func TestReplyAttachesToTheMessageAfterTheQueueChanged(t *testing.T) {
	f := &fakeRender{}
	r := &idRender{fakeRender: f}
	s := quietSink(r)
	s.turns.queueTrigger("s1", msgRef{ch: "c1", id: "m1", author: "u1"})
	s.turns.queueTrigger("s1", msgRef{ch: "c1", id: "m2", author: "u1"})
	s.handle(abandonedWithID("m1"))
	s.handle(humanWithID("m2", "même texte"))
	s.handle(sessionReply("inc1", "réponse"))

	if !slices.Equal(r.unreactedID, []string{"m2"}) {
		t.Fatalf("unreacted on %v, want the ack of m2 cleared when the reply lands", r.unreactedID)
	}
}

func TestAbandonRemovesTheAckOfTheRightMessage(t *testing.T) {
	f := &fakeRender{}
	r := &idRender{fakeRender: f}
	s := quietSink(r)
	s.turns.queueTrigger("s1", msgRef{ch: "c1", id: "m1", author: "u1"})
	s.turns.queueTrigger("s1", msgRef{ch: "c1", id: "m2", author: "u1"})
	s.handle(humanWithID("m2", "deuxième"))
	s.handle(abandonedWithID("m2"))

	if !slices.Equal(r.unreactedID, []string{"m2"}) {
		t.Fatalf("unreacted on %v, want the ack of m2 removed and nothing else", r.unreactedID)
	}
	if got := r.reactedOn(englishHead(headFail)); !slices.Equal(got, []string{"m2"}) {
		t.Fatalf("fail reactions on %v, want the failure shown on the abandoned m2", got)
	}
}

func abandonedWithID(id string) contracts.Event {
	return contracts.Event{SessionIncarnation: "inc1", Body: contracts.AbandonedEvent{Who: "alice", Text: "texte", MessageID: id}}
}

func TestAbandonOfAQueuedMessageLeavesTheOpenTurn(t *testing.T) {
	f := &fakeRender{}
	r := &idRender{fakeRender: f}
	s := quietSink(r)
	s.turns.queueTrigger("s1", msgRef{ch: "c1", id: "m1", author: "u1"})
	s.turns.queueTrigger("s1", msgRef{ch: "c1", id: "m2", author: "u1"})
	s.handle(humanWithID("m1", "premier"))
	s.handle(abandonedWithID("m2"))

	turn := s.turns.sessions["s1"]
	if turn == nil || !turn.open || turn.trigger.id != "m1" || len(turn.queued) != 0 {
		t.Fatalf("open turn = %+v, want it still open on m1 with an empty queue", turn)
	}
	if len(r.unreactedID) != 0 {
		t.Fatalf("unreacted on %v, want the ack of the open turn kept", r.unreactedID)
	}
	if got := r.reactedOn(englishHead(headFail)); !slices.Equal(got, []string{"m2"}) {
		t.Fatalf("fail reactions on %v, want the failure on the abandoned m2 only", got)
	}
}

func TestAbandonWithAnUnknownIDDoesNothing(t *testing.T) {
	f := &fakeRender{}
	r := &idRender{fakeRender: f}
	s := quietSink(r)
	s.turns.queueTrigger("s1", msgRef{ch: "c1", id: "m1", author: "u1"})
	s.handle(humanWithID("m1", "premier"))
	s.handle(abandonedWithID("m9"))

	turn := s.turns.sessions["s1"]
	if turn == nil || !turn.open || turn.trigger.id != "m1" {
		t.Fatalf("open turn = %+v, want it untouched by an abandon of m9", turn)
	}
	if len(r.unreactedID) != 0 || len(r.reactedOn(englishHead(headFail))) != 0 {
		t.Fatalf("unreacted %v, fail %v, want no reaction for an unknown id", r.unreactedID, r.reactedOn(englishHead(headFail)))
	}
}

func TestAbandonWithoutIDTouchesNeitherQueueNorAck(t *testing.T) {
	f := &fakeRender{}
	r := &idRender{fakeRender: f}
	s := quietSink(r)
	s.turns.queueTrigger("s1", msgRef{ch: "c1", id: "m1", author: "u1"})
	s.turns.queueTrigger("s1", msgRef{ch: "c1", id: "m2", author: "u1"})
	s.handle(humanWithID("m1", "premier"))
	s.handle(abandonedWithID(""))

	turn := s.turns.sessions["s1"]
	if turn == nil || !turn.open || turn.trigger.id != "m1" || len(turn.queued) != 1 || turn.queued[0].id != "m2" {
		t.Fatalf("turn = %+v, want the open turn on m1 and m2 still queued", turn)
	}
	if len(r.unreactedID) != 0 {
		t.Fatalf("unreacted on %v, want the ack of m1 kept", r.unreactedID)
	}
}

func TestStartingATurnLeavesTheEarlierQueuedMessageQueued(t *testing.T) {
	f := &fakeRender{}
	s := quietSink(f)
	s.turns.queueTrigger("s1", msgRef{ch: "c1", id: "m1", author: "u1"})
	s.turns.queueTrigger("s1", msgRef{ch: "c1", id: "m2", author: "u1"})
	s.turns.queueTrigger("s1", msgRef{ch: "c1", id: "m3", author: "u1"})
	s.handle(humanWithID("m2", "deuxième"))

	turn := s.turns.sessions["s1"]
	if turn == nil || turn.trigger.id != "m2" || len(turn.queued) != 2 || turn.queued[0].id != "m1" || turn.queued[1].id != "m3" {
		t.Fatalf("turn = %+v, want m2 started and m1, m3 still queued in order", turn)
	}
}

func TestStatusNoticesAddNoLineAndNoAction(t *testing.T) {
	f := &fakeRender{channel: "c1"}
	s := newTestSink(f)
	s.handle(armTurn(s, msgRef{ch: "c1", id: "u1", author: "42"}))
	s.handle(contracts.Event{Body: contracts.StatusTextEvent{Text: "Read x"}})
	lines, actions := len(s.pv.lines), s.pv.actions

	s.handle(contracts.Event{Body: contracts.StatusNoticeEvent{}})
	s.handle(contracts.Event{Body: contracts.StatusCoordinationEvent{}})

	if len(s.pv.lines) != lines || s.pv.actions != actions {
		t.Fatalf("lines %d, actions %d after notices, want %d and %d: a notice must not reach the progress card", len(s.pv.lines), s.pv.actions, lines, actions)
	}
}

func TestAbandonClosesTheTurnOpenedByAMessageDiscordNeverSaw(t *testing.T) {
	for name, messageID := range map[string]string{"from the terminal": "", "from another gateway": "telegram-7"} {
		t.Run(name, func(t *testing.T) {
			book := newTurnBook()
			book.queueTrigger("s1", pendingOf("m2"))
			book.startTurn("s1", messageID)
			book.silence("s1")

			dropped := book.abandon("s1", messageID)

			if dropped.id != "" {
				t.Fatalf("dropped %+v, want no Discord message marked as failed", dropped)
			}
			turn := book.sessions["s1"]
			if turn == nil || turn.open || turn.quiet || len(turn.queued) != 1 {
				t.Fatalf("turn = %+v, want it closed with m2 still queued", turn)
			}
		})
	}
}
