package discord

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/Herrscherd/dctl"
	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestThreadVerbsReachTheClient(t *testing.T) {
	ctx := context.Background()
	f := &fakeClient{}
	g := NewGateway(f, testRun(), testMessages(), testLog())

	if _, err := runText(ctx, cmdNamed(t, g, "thread", "list"),
		contracts.Input{Args: map[string]string{"id": "c1"}}); err != nil {
		t.Fatalf("thread list: %v", err)
	}
	if len(f.listed) != 1 || f.listed[0] != "c1" {
		t.Fatalf("thread list must ask the client for the channel's threads: %v", f.listed)
	}

	if _, err := runText(ctx, cmdNamed(t, g, "thread", "archive"),
		contracts.Input{Args: map[string]string{"id": "t1"}}); err != nil {
		t.Fatalf("thread archive: %v", err)
	}
	if len(f.archived) != 1 || f.archived[0] != "t1" {
		t.Fatalf("thread archive must reach the client with the thread id: %v", f.archived)
	}

	if _, err := runText(ctx, cmdNamed(t, g, "thread", "unarchive"),
		contracts.Input{Args: map[string]string{"id": "t1"}}); err != nil {
		t.Fatalf("thread unarchive: %v", err)
	}
	if len(f.unarchived) != 1 || f.unarchived[0] != "t1" {
		t.Fatalf("thread unarchive must reach the client with the thread id: %v", f.unarchived)
	}
}

func TestPinVerbsReachTheClient(t *testing.T) {
	ctx := context.Background()
	f := &fakeClient{}
	g := NewGateway(f, testRun(), testMessages(), testLog())
	in := contracts.Input{Args: map[string]string{"id": "c1", "msg": "m1"}}

	if _, err := runText(ctx, cmdNamed(t, g, "pins"), in); err != nil {
		t.Fatalf("pins: %v", err)
	}
	if len(f.pinsOf) != 1 || f.pinsOf[0] != "c1" {
		t.Fatalf("pins must ask the client for the channel's pinned messages: %v", f.pinsOf)
	}

	if _, err := runText(ctx, cmdNamed(t, g, "pin"), in); err != nil {
		t.Fatalf("pin: %v", err)
	}
	if len(f.pinned) != 1 || f.pinned[0] != (outPin{"c1", "m1"}) {
		t.Fatalf("pin must reach the client with its channel and message id: %v", f.pinned)
	}

	if _, err := runText(ctx, cmdNamed(t, g, "unpin"), in); err != nil {
		t.Fatalf("unpin: %v", err)
	}
	if len(f.unpinned) != 1 || f.unpinned[0] != (outPin{"c1", "m1"}) {
		t.Fatalf("unpin must reach the client with its channel and message id: %v", f.unpinned)
	}
}

func TestThreadAndPinVerbsWrapTheClientError(t *testing.T) {
	sentinel := errors.New("discord says no")
	ctx := context.Background()
	in := contracts.Input{Args: map[string]string{"id": "c1", "msg": "m1"}}
	tests := []struct {
		name   string
		client *fakeClient
		path   []string
	}{
		{"thread list", &fakeClient{threadListErr: sentinel}, []string{"thread", "list"}},
		{"thread archive", &fakeClient{threadOpErr: sentinel}, []string{"thread", "archive"}},
		{"thread unarchive", &fakeClient{threadOpErr: sentinel}, []string{"thread", "unarchive"}},
		{"pins", &fakeClient{pinnedErr: sentinel}, []string{"pins"}},
		{"pin", &fakeClient{pinErr: sentinel}, []string{"pin"}},
		{"unpin", &fakeClient{pinErr: sentinel}, []string{"unpin"}},
	}
	for _, tc := range tests {
		g := NewGateway(tc.client, testRun(), testMessages(), testLog())
		if _, err := runText(ctx, cmdNamed(t, g, tc.path...), in); !errors.Is(err, sentinel) {
			t.Errorf("%s must wrap the client error, got %v", tc.name, err)
		}
	}
}

func TestThreadListRendersIDsAndNeutralisesNames(t *testing.T) {
	ctx := context.Background()
	f := &fakeClient{threadList: []dctl.Channel{{ID: "t1", Name: "@everyone bilan"}, {ID: "t2", Name: "suite"}}}
	g := NewGateway(f, testRun(), testMessages(), testLog())
	out, err := runText(ctx, cmdNamed(t, g, "thread", "list"),
		contracts.Input{Args: map[string]string{"id": "c1"}})
	if err != nil {
		t.Fatalf("thread list: %v", err)
	}
	lines := strings.Split(out, "\n")
	if len(lines) != 2 || !strings.HasPrefix(lines[0], "t1 ") || !strings.HasPrefix(lines[1], "t2 ") {
		t.Fatalf("each thread must render on its own line with its id first: %q", out)
	}
	if strings.Contains(out, "@everyone") {
		t.Fatalf("a thread name must not carry a live mention: %q", out)
	}

	f = &fakeClient{}
	g = NewGateway(f, testRun(), testMessages(), testLog())
	out, err = runText(ctx, cmdNamed(t, g, "thread", "list"),
		contracts.Input{Args: map[string]string{"id": "c1"}})
	if err != nil {
		t.Fatalf("empty thread list: %v", err)
	}
	if out != "(no active threads)" {
		t.Fatalf("an empty thread list must say so, got %q", out)
	}
}

func TestPinsRendersThePinnedMessages(t *testing.T) {
	ctx := context.Background()
	operatorNote := dctl.Message{ID: "m2", Author: dctl.Author{ID: "bot"}, Content: operatorOnlyMark + "lien secret"}
	f := &fakeClient{pinnedList: []dctl.Message{{ID: "m1", Content: "règle du salon"}, operatorNote}}
	g := NewGateway(f, testRun(), testMessages(), testLog())
	g.selfID = "bot"
	out, err := runText(ctx, cmdNamed(t, g, "pins"),
		contracts.Input{Args: map[string]string{"id": "c1"}})
	if err != nil {
		t.Fatalf("pins: %v", err)
	}
	if !strings.Contains(out, "règle du salon") {
		t.Fatalf("pins must render the pinned message content: %q", out)
	}
	if strings.Contains(out, "lien secret") {
		t.Fatalf("pins must keep a post meant for the operator out of the session: %q", out)
	}
}
