package discord

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/dctl"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/gateway"
)

type pairRig struct {
	r      *router
	ctrl   *fakeCtrl
	binds  *bindStore
	client *fakeClient
	f      *fakeRender
	opener *fakeDMOpener
	g      *Gateway
}

func newPairRig(t *testing.T) pairRig {
	t.Helper()
	ctrl, c, f := newFakeCtrl(), &fakeClient{}, &fakeRender{}
	ctrl.repos = []gateway.RepoRef{{Name: "herrscher", Local: true}}
	binds := newBindStore(filepath.Join(t.TempDir(), "router.json"), testLog())
	sinks := newSinks(testWiring(f), staticLevels(levelSilent))
	cfg := routerConfig{
		appID:   "app1",
		access:  accessSettings{users: newIDSet("*")},
		address: defaultAddress("app1"),
		scope:   defaultScope(),
	}
	r := newRouter(func() gateway.SessionControl { return ctrl }, c, binds, sinks, testMessages(), testLog(), cfg)
	opener := &fakeDMOpener{}
	g := dmGateway(c, opener)
	g.slash = &slash{binds: binds, ctrl: ctrl}
	g.sinks = sinks
	sinks.rooms.nameOf = g.sessionNameOf
	sinks.rooms.boundTo = binds.SessionsIn
	return pairRig{r: r, ctrl: ctrl, binds: binds, client: c, f: f, opener: opener, g: g}
}

func (p pairRig) bind(t *testing.T, slot, session, incarnation string) {
	t.Helper()
	p.ctrl.live[session] = true
	p.ctrl.sessions = append(p.ctrl.sessions, contracts.SessionInfo{Name: session, Incarnation: incarnation, ChannelID: "c1"})
	if err := p.binds.Bind(slot, session); err != nil {
		t.Fatalf("Bind: %v", err)
	}
}

func pairMsg(id, author, text string) messageCreate {
	return messageCreate{
		ID: id, ChannelID: "c1", GuildID: "g1", Content: text,
		Author:   dctl.Author{ID: author, Username: author},
		Mentions: []dctl.Author{{ID: "app1"}},
	}
}

func TestPairSessionsInOneChannel(t *testing.T) {
	ctx := context.Background()
	p := newPairRig(t)
	p.bind(t, "c1:owner1", "sessA", "incA")
	p.bind(t, "c1:u-b", "sessB", "incB")
	if err := p.binds.SetOpener("sessA", "incA", "owner1"); err != nil {
		t.Fatalf("SetOpener: %v", err)
	}

	p.r.onMessage(ctx, pairMsg("m1", "owner1", "bonjour A"))
	p.r.onMessage(ctx, pairMsg("m2", "u-b", "bonjour B"))
	if len(p.ctrl.submitted["sessA"]) != 1 || len(p.ctrl.submitted["sessB"]) != 1 {
		t.Fatalf("submitted A=%d B=%d, want one message each", len(p.ctrl.submitted["sessA"]), len(p.ctrl.submitted["sessB"]))
	}

	_, err := p.g.dmUser(withPrincipal("session:sessA"), dmInput("u-b", "salut"))
	requireRefused(t, err)
	if strings.Contains(err.Error(), "u-b") || len(p.opener.opened) != 0 {
		t.Fatalf("A reached u-b: err=%v opened=%v", err, p.opener.opened)
	}

	_, err = p.g.dmUser(withPrincipal("session:sessB"), dmInput("owner1", "salut"))
	requireRefused(t, err)
	if len(p.opener.opened) != 0 {
		t.Fatalf("B reached owner1: opened=%v", p.opener.opened)
	}

	if _, err := p.g.dmUser(withPrincipal("session:sessA"), dmInput("owner1", "rappel")); err != nil {
		t.Fatalf("A to its opener: %v", err)
	}
	if len(p.opener.opened) != 1 || p.opener.opened[0] != "owner1" {
		t.Fatalf("opened = %v, want owner1 only", p.opener.opened)
	}

	openSessionATurn(p)
	if _, err := p.g.silenceTurn(withPrincipal("session:sessA"), command.Input{}); err != nil {
		t.Fatalf("silenceTurn A: %v", err)
	}
	s := p.r.sinks.at("c1")
	s.handle(sessionReply("incB", "réponse de B"))
	if len(p.f.posts) != 1 || !strings.Contains(p.f.posts[0], "réponse de B") {
		t.Fatalf("posts = %v, want B's reply posted although A is quiet", p.f.posts)
	}

	s.handle(sessionReply("incA", "réponse de A"))
	if len(p.f.posts) != 1 {
		t.Fatalf("posts = %v, want A's quiet reply not posted", p.f.posts)
	}
}

func TestPairBTurnDoesNotResetAQuietFlag(t *testing.T) {
	ctx := context.Background()
	p := newPairRig(t)
	p.bind(t, "c1:owner1", "sessA", "incA")
	p.bind(t, "c1:u-b", "sessB", "incB")

	p.r.onMessage(ctx, pairMsg("m1", "owner1", "tâche A"))
	openSessionATurn(p)
	if _, err := p.g.silenceTurn(withPrincipal("session:sessA"), command.Input{}); err != nil {
		t.Fatalf("silenceTurn A: %v", err)
	}
	p.r.onMessage(ctx, pairMsg("m2", "u-b", "question B"))
	s := p.r.sinks.at("c1")
	s.handle(contracts.Event{Body: contracts.HumanEvent{}})
	s.handle(sessionReply("incB", "réponse de B"))
	s.handle(sessionReply("incA", "réponse de A"))

	if len(p.f.posts) != 1 || !strings.Contains(p.f.posts[0], "réponse de B") {
		t.Fatalf("posts = %v, want only B's reply", p.f.posts)
	}
}

func TestPairAbandonedQuietTurnWithItsIncarnationReleasesTheFlag(t *testing.T) {
	ctx := context.Background()
	p := newPairRig(t)
	p.bind(t, "c1:owner1", "sessA", "incA")

	p.r.onMessage(ctx, pairMsg("m1", "owner1", "première tâche"))
	openSessionATurn(p)
	if _, err := p.g.silenceTurn(withPrincipal("session:sessA"), command.Input{}); err != nil {
		t.Fatalf("silenceTurn: %v", err)
	}
	s := p.r.sinks.at("c1")
	s.handle(contracts.Event{SessionIncarnation: "incA", Body: contracts.AbandonedEvent{MessageID: "m1"}})
	p.r.onMessage(ctx, pairMsg("m2", "owner1", "tâche suivante, non liée"))
	s.handle(sessionReply("incA", "réponse à la tâche suivante"))

	if len(p.f.posts) != 1 || !strings.Contains(p.f.posts[0], "réponse à la tâche suivante") {
		t.Fatalf("posts = %v, want the unrelated next answer posted", p.f.posts)
	}
}

func TestPairAbandonedQuietTurnWithoutIncarnationReleasesTheOnlySessionsFlag(t *testing.T) {
	ctx := context.Background()
	p := newPairRig(t)
	p.bind(t, "c1:owner1", "sessA", "incA")

	p.r.onMessage(ctx, pairMsg("m1", "owner1", "première tâche"))
	openSessionATurn(p)
	if _, err := p.g.silenceTurn(withPrincipal("session:sessA"), command.Input{}); err != nil {
		t.Fatalf("silenceTurn: %v", err)
	}
	s := p.r.sinks.at("c1")
	s.handle(contracts.Event{Body: contracts.AbandonedEvent{MessageID: "m1"}})
	p.r.onMessage(ctx, pairMsg("m2", "owner1", "tâche suivante"))
	s.handle(sessionReply("incA", "réponse à la tâche suivante"))

	if len(p.f.posts) != 1 || !strings.Contains(p.f.posts[0], "réponse à la tâche suivante") {
		t.Fatalf("posts = %v, want the next answer posted once the abandoned quiet turn is closed", p.f.posts)
	}
}

func TestPairUnattributedReplyInOneSessionChannelEndsTheQuietTurn(t *testing.T) {
	ctx := context.Background()
	p := newPairRig(t)
	p.bind(t, "c1:owner1", "sessA", "incA")

	p.r.onMessage(ctx, pairMsg("m1", "owner1", "première tâche"))
	openSessionATurn(p)
	if _, err := p.g.silenceTurn(withPrincipal("session:sessA"), command.Input{}); err != nil {
		t.Fatalf("silenceTurn: %v", err)
	}
	s := p.r.sinks.at("c1")
	s.handle(contracts.Event{Body: contracts.ReplyEvent{Text: "réponse sans incarnation"}})
	if len(p.f.posts) != 0 {
		t.Fatalf("posts = %v, want the unattributed reply of the sole session kept quiet", p.f.posts)
	}

	p.r.onMessage(ctx, pairMsg("m2", "owner1", "tâche suivante"))
	s.handle(sessionReply("incA", "réponse à la tâche suivante"))
	if len(p.f.posts) != 1 || !strings.Contains(p.f.posts[0], "réponse à la tâche suivante") {
		t.Fatalf("posts = %v, want the next answer posted", p.f.posts)
	}
}

func TestPairUnattributedReplyInTwoSessionChannelIsPostedAndKeepsTheFlag(t *testing.T) {
	ctx := context.Background()
	p := newPairRig(t)
	p.bind(t, "c1:owner1", "sessA", "incA")
	p.bind(t, "c1:u-b", "sessB", "incB")

	p.r.onMessage(ctx, pairMsg("m1", "owner1", "tâche A"))
	openSessionATurn(p)
	if _, err := p.g.silenceTurn(withPrincipal("session:sessA"), command.Input{}); err != nil {
		t.Fatalf("silenceTurn: %v", err)
	}
	s := p.r.sinks.at("c1")
	s.handle(contracts.Event{Body: contracts.ReplyEvent{Text: "réponse sans incarnation"}})
	if len(p.f.posts) != 1 || !strings.Contains(p.f.posts[0], "réponse sans incarnation") {
		t.Fatalf("posts = %v, want the unattributed reply posted when two sessions share the channel", p.f.posts)
	}

	s.handle(sessionReply("incA", "réponse de A"))
	if len(p.f.posts) != 1 {
		t.Fatalf("posts = %v, want the flag kept for A's next final reply", p.f.posts)
	}
}

func openSessionATurn(p pairRig) {
	p.r.sinks.at("c1").handle(contracts.Event{SessionIncarnation: "incA", Body: contracts.HumanEvent{MessageID: "m1"}})
}
