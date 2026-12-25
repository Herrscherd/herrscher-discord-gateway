package discord

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/dctl"
	contracts "github.com/Herrscherd/herrscher-contracts"
)

func newGuildRouter(t *testing.T, tune func(*routerConfig)) (*router, *fakeCtrl) {
	t.Helper()
	ctrl, c := newFakeCtrl(), &fakeClient{}
	ctrl.repos = []contracts.RepoRef{{Name: "herrscher", Local: true}}
	binds := newBindStore(filepath.Join(t.TempDir(), "router.json"), testLog())
	cfg := routerConfig{
		appID:           "app1",
		agent:           "persona",
		contextMessages: 0,
		access:          accessSettings{users: newIDSet("*")},
		address:         defaultAddress("app1"),
		scope:           defaultScope(),
	}
	if tune != nil {
		tune(&cfg)
	}
	r := newRouter(func() contracts.SessionControl { return ctrl }, c, binds,
		newSinks(testRun(), &fakeRender{}, staticLevels(levelSilent), "", false, testMessages(), testLog()), testMessages(), testLog(), cfg)
	return r, ctrl
}

func guildPing(author, text string, mention bool) messageCreate {
	m := messageCreate{
		ID: "m-" + author, ChannelID: "c1", GuildID: "g1", Content: text,
		Author: dctl.Author{ID: author, Username: author},
	}
	if mention {
		m.Mentions = []dctl.Author{{ID: "app1"}}
	}
	return m
}

func TestTwoPeopleInAChannelGetTwoSessions(t *testing.T) {
	r, ctrl := newGuildRouter(t, nil)
	requireNoError(t, r.binds.SetRepo("c1", "local:herrscher"))

	r.onMessage(context.Background(), guildPing("u1", "fix the login bug", true))
	r.onMessage(context.Background(), guildPing("u2", "and the signup one", true))

	if len(ctrl.created) != 2 {
		t.Fatalf("created = %+v, want one session per person", ctrl.created)
	}
	if ctrl.created[0].Name == ctrl.created[1].Name {
		t.Fatalf("both people landed in %q", ctrl.created[0].Name)
	}
	for _, s := range ctrl.created {
		if s.ChannelID != "c1" {
			t.Fatalf("session %q answers in %q, want the channel it was asked in", s.Name, s.ChannelID)
		}
	}
}

func TestOnePersonKeepsOneSessionAcrossTurns(t *testing.T) {
	r, ctrl := newGuildRouter(t, nil)
	requireNoError(t, r.binds.SetRepo("c1", "local:herrscher"))

	r.onMessage(context.Background(), guildPing("u1", "fix the login bug", true))
	r.onMessage(context.Background(), guildPing("u1", "now the tests", true))

	if len(ctrl.created) != 1 {
		t.Fatalf("created = %+v, want one session reused", ctrl.created)
	}
	if got := ctrl.submitted[ctrl.created[0].Name]; len(got) != 2 {
		t.Fatalf("submitted %d turns, want 2 into the same session", len(got))
	}
}

func TestASharedChannelPutsEveryoneInOneSession(t *testing.T) {
	r, ctrl := newGuildRouter(t, func(c *routerConfig) { c.scope.groupPerUser = false })
	requireNoError(t, r.binds.SetRepo("c1", "local:herrscher"))

	r.onMessage(context.Background(), guildPing("u1", "fix the login bug", true))
	r.onMessage(context.Background(), guildPing("u2", "and the signup one", true))

	if len(ctrl.created) != 1 {
		t.Fatalf("created = %+v, want one shared session", ctrl.created)
	}
	turns := ctrl.submitted[ctrl.created[0].Name]
	if len(turns) != 2 {
		t.Fatalf("submitted %d turns into the shared session, want 2", len(turns))
	}
	if !turns[0].Context.Shared || !turns[0].Context.Opening {
		t.Fatalf("the opening turn of a shared session did not say so: %+v", turns[0].Context)
	}
	for i, want := range []struct{ speaker, text string }{{"u1", "fix the login bug"}, {"u2", "and the signup one"}} {
		if turns[i].Context.Speaker.Name != want.speaker || turns[i].Text != want.text {
			t.Fatalf("turn %d = %q from %+v, want %q from %q", i, turns[i].Text, turns[i].Context.Speaker, want.text, want.speaker)
		}
	}
}

func TestAmbientModeAnswersWithoutBeingMentioned(t *testing.T) {
	r, ctrl := newGuildRouter(t, nil)
	requireNoError(t, r.binds.SetRepo("c1", "local:herrscher"))
	requireNoError(t, r.binds.SetMode("c1", ambientMode))

	r.onMessage(context.Background(), guildPing("u1", "quelqu'un sait pourquoi le build casse ?", false))

	if len(ctrl.created) != 1 {
		t.Fatalf("created = %+v, want the bot to have answered an ambient channel", ctrl.created)
	}
}

func TestANormalChannelIgnoresWhatIsNotAddressedToIt(t *testing.T) {
	r, ctrl := newGuildRouter(t, nil)
	requireNoError(t, r.binds.SetRepo("c1", "local:herrscher"))

	r.onMessage(context.Background(), guildPing("u1", "quelqu'un sait pourquoi le build casse ?", false))

	if len(ctrl.created) != 0 {
		t.Fatalf("created = %+v, want silence: nobody addressed the bot", ctrl.created)
	}
}

func TestOffModeIgnoresEvenAMention(t *testing.T) {
	r, ctrl := newGuildRouter(t, nil)
	requireNoError(t, r.binds.SetRepo("c1", "local:herrscher"))
	requireNoError(t, r.binds.SetMode("c1", offMode))

	r.onMessage(context.Background(), guildPing("u1", "fix the login bug", true))

	if len(ctrl.created) != 0 {
		t.Fatalf("created = %+v, want silence: this channel is off", ctrl.created)
	}
}

func TestAnUnauthorizedMentionIsIgnored(t *testing.T) {
	r, ctrl := newGuildRouter(t, func(c *routerConfig) { c.access.users = newIDSet("u9") })
	requireNoError(t, r.binds.SetRepo("c1", "local:herrscher"))

	r.onMessage(context.Background(), guildPing("u1", "fix the login bug", true))

	if len(ctrl.created) != 0 {
		t.Fatalf("created = %+v, want silence: u1 is not on the allowlist", ctrl.created)
	}
}

func TestTheConfiguredPersonaRunsEverySessionItOpens(t *testing.T) {
	r, ctrl := newGuildRouter(t, func(c *routerConfig) { c.agent = "greeter" })
	requireNoError(t, r.binds.SetRepo("c1", "local:herrscher"))

	r.onMessage(context.Background(), guildPing("u1", "fix the login bug", true))

	if len(ctrl.created) != 1 || ctrl.created[0].Agent != "greeter" {
		t.Fatalf("created = %+v, want the session to run as the configured persona", ctrl.created)
	}
}

func TestDeletingAChannelClosesEveryonesSession(t *testing.T) {
	r, ctrl := newGuildRouter(t, nil)
	requireNoError(t, r.binds.SetRepo("c1", "local:herrscher"))
	r.onMessage(context.Background(), guildPing("u1", "fix the login bug", true))
	r.onMessage(context.Background(), guildPing("u2", "and the signup one", true))

	r.onChannelGone(context.Background(), "c1")

	if len(ctrl.closed) != 2 {
		t.Fatalf("closed = %+v, want every session the room held", ctrl.closed)
	}
	if got := r.binds.SessionsIn("c1"); len(got) != 0 {
		t.Fatalf("bindings survived the room: %v", got)
	}
}

func TestChoicePickGoesToTheSessionOfWhoeverClicked(t *testing.T) {
	r, ctrl := newGuildRouter(t, nil)
	requireNoError(t, r.binds.SetRepo("c1", "local:herrscher"))
	r.onMessage(context.Background(), guildPing("u1", "fix the login bug", true))
	r.onMessage(context.Background(), guildPing("u2", "and the signup one", true))
	for _, si := range ctrl.Sessions() {
		ctrl.live[si.Name] = true
	}

	if msg := r.onChoicePick(context.Background(), "c1", "u2", false, "yes"); msg != "" {
		t.Fatalf("onChoicePick = %q, want the pick to land", msg)
	}
	mine := r.binds.Session(r.cfg.scope.slot(chatChannel, "c1", "u2"))
	if mine == "" {
		t.Fatal("u2 holds no session in c1")
	}
	if got := ctrl.picked[mine]; len(got) != 1 || got[0] != "yes" {
		t.Fatalf("picked = %v, want u2's own session to have received the answer", ctrl.picked)
	}
}

func TestProjectlessGuildPingOpensTheAskersSessionWithoutAProject(t *testing.T) {
	r, ctrl := newGuildRouter(t, nil)

	r.onMessage(context.Background(), guildPing("u1", "fix the login bug", true))

	if len(ctrl.created) != 1 || ctrl.created[0].Project != "" {
		t.Fatalf("created = %+v, want one session for the asker with no project yet", ctrl.created)
	}
	if got := r.binds.Session(r.cfg.scope.slot(chatChannel, "c1", "u1")); got != ctrl.created[0].Name {
		t.Fatalf("u1 holds %q, want the new session", got)
	}
}

func TestProjectlessSupportPingOpensAThreadUnderTheChannel(t *testing.T) {
	r, ctrl := newGuildRouter(t, nil)
	if err := r.binds.SetMode("c1", supportMode); err != nil {
		t.Fatal(err)
	}

	r.onMessage(context.Background(), guildPing("u1", "fix the login bug", true))

	if len(ctrl.created) != 1 {
		t.Fatalf("created = %+v, want one session for the ping", ctrl.created)
	}
	thread := ctrl.created[0].ChannelID
	if thread == "" || thread == "c1" || !r.binds.IsThread(thread) {
		t.Fatalf("session channel = %q, want a thread of its own", thread)
	}
	if got := r.binds.Parent(thread); got != "c1" {
		t.Fatalf("Parent(%s) = %q, want c1", thread, got)
	}
}

func requireNoError(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
