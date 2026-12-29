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
