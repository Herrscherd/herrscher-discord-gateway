package discord

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher-contracts/gateway"
)

func TestRenameBotKeepsTheLiveConnectionAndMovesItToTheNewName(t *testing.T) {
	identify := make(chan identified, 8)
	var calls []string
	g := newRoutedDesk(t, deskRoutes(oneGuild()), deskVoice(), &calls)
	socket := newWS(identifyingGateway(t, identify), "tok", testLog(), nil, nil, nil)
	g.voices.attach(g.voices.slot(deskAgent), socket)
	stop := runUntilStopped(t, socket)
	defer stop()
	waitForIdentify(t, identify, func(identified) bool { return true }, "the first connection")

	if err := g.RenameBot(context.Background(), deskAgent, "carl"); err != nil {
		t.Fatalf("RenameBot error = %v", err)
	}
	if _, ok := g.voices.ownOf("carl"); !ok {
		t.Fatal("the bot is not known under the new name carl")
	}
	if _, ok := g.voices.ownOf(deskAgent); ok {
		t.Fatalf("the bot is still known under the old name %s", deskAgent)
	}
	if got := g.voices.socketOf("carl"); got != socket {
		t.Fatal("the live socket is not attached under the new name")
	}
	if got := g.voices.socketOf(deskAgent); got != nil {
		t.Fatal("the live socket is still attached under the old name")
	}
	select {
	case got := <-identify:
		t.Fatalf("RenameBot identified again with intents %d, want the connection kept", got.intents)
	case <-time.After(300 * time.Millisecond):
	}
}

func TestRenameBotSendsTheNewNameThroughItsOwnBot(t *testing.T) {
	var calls []string
	g := newRoutedDesk(t, deskRoutes(oneGuild()), deskVoice(), &calls)
	own, _ := g.voices.ownOf(deskAgent)

	if err := g.RenameBot(context.Background(), deskAgent, "carl"); err != nil {
		t.Fatalf("RenameBot error = %v", err)
	}
	renamed := g.voices.at("chan@carl")
	if renamed.client != own.client {
		t.Fatal("a reply of the new name does not go out through the bot it owns")
	}
	if renamed.header != "" {
		t.Fatalf("header = %q, want none for an agent with its own bot", renamed.header)
	}
}

func TestRenameBotLetsTheOldNameHaveNoBotAnymore(t *testing.T) {
	var calls []string
	g := newRoutedDesk(t, deskRoutes(oneGuild()), deskVoice(), &calls)

	if err := g.RenameBot(context.Background(), deskAgent, "carl"); err != nil {
		t.Fatalf("RenameBot error = %v", err)
	}
	if err := g.RenameBot(context.Background(), deskAgent, "dave"); !errors.Is(err, gateway.ErrNoOwnBot) {
		t.Fatalf("RenameBot from the old name error = %v, want ErrNoOwnBot", err)
	}
}

func TestRenameBotToTheSameNameChangesNothing(t *testing.T) {
	var calls []string
	g := newRoutedDesk(t, deskRoutes(oneGuild()), deskVoice(), &calls)
	before, _ := g.voices.ownOf(deskAgent)

	if err := g.RenameBot(context.Background(), deskAgent, deskAgent); err != nil {
		t.Fatalf("RenameBot error = %v", err)
	}
	after, ok := g.voices.ownOf(deskAgent)
	if !ok || after.client != before.client {
		t.Fatal("renaming to the same name moved or dropped the bot")
	}
}

func TestRenameBotRefusesANameHeldByAnotherLiveBotWithoutChangingAnything(t *testing.T) {
	bots := newVoiceBots(nil)
	bots.register(bots.slot("bob"), nil, "bot-bob")
	bots.register(bots.slot("carl"), nil, "bot-carl")
	g := &Gateway{voices: bots, log: testLog()}

	err := g.RenameBot(context.Background(), "bob", "carl")
	if !errors.Is(err, errBotNameTaken) {
		t.Fatalf("RenameBot error = %v, want errBotNameTaken", err)
	}
	if bob, ok := bots.ownOf("bob"); !ok || bob.appID != "bot-bob" {
		t.Fatal("the refused rename moved bob's bot")
	}
	if carl, ok := bots.ownOf("carl"); !ok || carl.appID != "bot-carl" {
		t.Fatal("the refused rename touched carl's bot")
	}
}

func TestRenameBotRefusesAnInvalidNameWithoutChangingAnything(t *testing.T) {
	bots := newVoiceBots(nil)
	bots.register(bots.slot("bob"), nil, "bot-bob")
	g := &Gateway{voices: bots, log: testLog()}

	if err := g.RenameBot(context.Background(), "bob", "not valid!"); !errors.Is(err, errBadBotName) {
		t.Fatalf("RenameBot error = %v, want errBadBotName", err)
	}
	if _, ok := bots.ownOf("bob"); !ok {
		t.Fatal("the refused rename dropped bob's bot")
	}
}

func TestRenameBotOfAnAgentWithoutABotIsRefused(t *testing.T) {
	g := &Gateway{voices: newVoiceBots(nil), log: testLog()}

	if err := g.RenameBot(context.Background(), "alice", "carl"); !errors.Is(err, gateway.ErrNoOwnBot) {
		t.Fatalf("RenameBot error = %v, want ErrNoOwnBot", err)
	}
}

func TestPendingBotFinishesUnderTheNewName(t *testing.T) {
	release := make(chan struct{})
	bots := newVoiceBots(nil)
	voices := []gateway.AgentVoice{{Agent: "bob", Reply: gateway.ReplyOnMention, Token: botToken(t, "slow")}}
	g := &Gateway{log: testLog(), voices: bots, agents: agentConnector{newBot: botsWith(slowAppID{release})}}
	bindings := g.expectAgents(voices)
	bindDone := make(chan []*ws, 1)
	go func() {
		bindDone <- g.bindAgents(context.Background(), voices, bindings)
	}()

	if err := g.RenameBot(context.Background(), "bob", "carl"); err != nil {
		t.Fatalf("RenameBot while bob is identifying error = %v", err)
	}
	close(release)
	sockets := <-bindDone

	if len(sockets) != 1 {
		t.Fatalf("sockets = %d, want the renamed agent to get its connection", len(sockets))
	}
	if carl, ok := bots.ownOf("carl"); !ok || carl.appID != "42" {
		t.Fatalf("carl's bot = %+v, %v, want the bot identified under the new name", carl, ok)
	}
	if _, ok := bots.ownOf("bob"); ok {
		t.Fatal("the bot finished under the old name")
	}
	if bots.socketOf("carl") != sockets[0] {
		t.Fatal("the connection is not attached under the new name")
	}
}

func TestRenameBotOfAPendingBotIsAccepted(t *testing.T) {
	release := make(chan struct{})
	bots := newVoiceBots(nil)
	voices := []gateway.AgentVoice{{Agent: "bob", Token: botToken(t, "slow")}}
	g := &Gateway{log: testLog(), voices: bots, agents: agentConnector{newBot: botsWith(slowAppID{release})}}
	bindings := g.expectAgents(voices)
	bindDone := make(chan []*ws, 1)
	go func() {
		bindDone <- g.bindAgents(context.Background(), voices, bindings)
	}()
	t.Cleanup(func() {
		close(release)
		<-bindDone
	})

	if err := g.RenameBot(context.Background(), "bob", "carl"); err != nil {
		t.Fatalf("RenameBot error = %v, want the pending bot renamed", err)
	}
}
