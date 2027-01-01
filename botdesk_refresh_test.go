package discord

import (
	"context"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher-contracts/gateway"
)

func TestRefreshBotAsksForTheContentIntentOnceOnTheLiveSocket(t *testing.T) {
	identify := make(chan identified, 8)
	var calls []string
	voice := deskVoice()
	voice.Reply = gateway.ReplyInChannels
	g := newRoutedDesk(t, deskRoutes(oneGuild()), voice, &calls)
	socket := newWS(identifyingGateway(t, identify), "tok", testLog(), nil, nil, nil)
	g.voices.attach(g.voices.slot(deskAgent), socket)
	stop := runUntilStopped(t, socket)
	defer stop()
	waitForIdentify(t, identify, func(identified) bool { return true }, "the first connection")

	if err := g.RefreshBot(context.Background(), deskAgent); err != nil {
		t.Fatalf("RefreshBot error = %v", err)
	}
	waitForIdentify(t, identify, func(got identified) bool { return got.intents&intentMessageContent != 0 }, "the restarted connection with the content intent")

	if err := g.RefreshBot(context.Background(), deskAgent); err != nil {
		t.Fatalf("second RefreshBot error = %v", err)
	}
	select {
	case got := <-identify:
		t.Fatalf("second RefreshBot identified again with intents %d, want no restart", got.intents)
	case <-time.After(300 * time.Millisecond):
	}
}

func TestRefreshBotLeavesTheContentIntentOffForAMentionAgent(t *testing.T) {
	identify := make(chan identified, 8)
	var calls []string
	g := newRoutedDesk(t, deskRoutes(oneGuild()), deskVoice(), &calls)
	socket := newWS(identifyingGateway(t, identify), "tok", testLog(), nil, nil, nil)
	g.voices.attach(g.voices.slot(deskAgent), socket)
	stop := runUntilStopped(t, socket)
	defer stop()
	waitForIdentify(t, identify, func(identified) bool { return true }, "the first connection")

	if err := g.RefreshBot(context.Background(), deskAgent); err != nil {
		t.Fatalf("RefreshBot error = %v", err)
	}
	select {
	case got := <-identify:
		t.Fatalf("RefreshBot identified with intents %d, want no restart for a mention agent", got.intents)
	case <-time.After(300 * time.Millisecond):
	}
}

func TestSocketReadsContentOnlyWithTheIntent(t *testing.T) {
	socket := newWS("wss://example.invalid", "tok", testLog(), nil, nil, nil)
	if socket.readsContent() {
		t.Fatal("readsContent() = true on a socket without the content intent")
	}
	socket.requireContent()
	if !socket.readsContent() {
		t.Fatal("readsContent() = false after requiring the content intent")
	}
}
