package discord

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestSessionNameIsReadOnceThenCached(t *testing.T) {
	g := NewGateway(&fakeClient{}, testRun(), testMessages(), testLog())
	ctrl := &countingCtrl{fakeCtrl: &fakeCtrl{sessions: []contracts.SessionInfo{{Name: "s1", Incarnation: "inc1"}}}}
	g.slash = &slash{ctrl: ctrl}

	for range 3 {
		if got := g.sessionNameOf("inc1"); got != "s1" {
			t.Fatalf("sessionNameOf = %q, want s1", got)
		}
	}
	if ctrl.calls != 1 {
		t.Fatalf("Sessions called %d times, want one lookup for repeated names", ctrl.calls)
	}
}

func TestSessionNameIsRefreshedOnAMiss(t *testing.T) {
	g := NewGateway(&fakeClient{}, testRun(), testMessages(), testLog())
	ctrl := &countingCtrl{fakeCtrl: &fakeCtrl{sessions: []contracts.SessionInfo{{Name: "s1", Incarnation: "inc1"}}}}
	g.slash = &slash{ctrl: ctrl}
	g.sessionNameOf("inc1")

	ctrl.sessions = []contracts.SessionInfo{{Name: "s9", Incarnation: "inc9"}}
	if got := g.sessionNameOf("inc9"); got != "s9" {
		t.Fatalf("sessionNameOf(inc9) = %q, want s9 after a refresh", got)
	}
	if ctrl.calls != 2 {
		t.Fatalf("Sessions called %d times, want one refresh on the miss", ctrl.calls)
	}
}
