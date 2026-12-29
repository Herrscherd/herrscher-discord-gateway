package discord

import (
	"context"
	"errors"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/dctl"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher-contracts/i18n"
)

func sessionLanguageOf(ctrl *fakeCtrl, channel string, lang i18n.Language) {
	ctrl.sessions = []contracts.SessionInfo{{Name: "ch-" + channel, ChannelID: channel, Language: lang}}
}

func sentTo(c *fakeClient, channel, content string) bool {
	for _, m := range c.sent {
		if m.channel == channel && m.content == content {
			return true
		}
	}
	return false
}

func supportThreadDenied(t *testing.T, language i18n.Language) (*router, *fakeCtrl, *fakeClient) {
	t.Helper()
	r, ctrl, c := newTestRouterOn(t, bindStoreInMode(t, supportMode))
	ctrl.repos = []gateway.RepoRef{{Name: "herrscher", Local: true}}
	c.publicErr = errors.New("403: Missing Permissions")
	sessionLanguageOf(ctrl, "c1", language)
	return r, ctrl, c
}

func TestSessionChannelNoticesSpeakTheSessionLanguage(t *testing.T) {
	r, _, c := supportThreadDenied(t, i18n.French)

	r.onMessage(context.Background(), supportPing("m1", "corrige herrscher"))

	if want := frenchReply(t, "discord.thread.public_denied"); !sentTo(c, "c1", want) {
		t.Fatalf("sent = %+v, want %q in the session's French", c.sent, want)
	}
}

func TestUnknownSessionLanguageFallsBackToTheOperatorLanguage(t *testing.T) {
	r, _, c := supportThreadDenied(t, 0)
	r.msgs = testMessages().in(i18n.French)

	r.onMessage(context.Background(), supportPing("m1", "corrige herrscher"))

	if want := frenchReply(t, "discord.thread.public_denied"); !sentTo(c, "c1", want) {
		t.Fatalf("sent = %+v, want the operator's French %q", c.sent, want)
	}
}

func TestSessionLanguageBeatsTheOperatorLanguage(t *testing.T) {
	r, _, c := supportThreadDenied(t, i18n.English)
	r.msgs = testMessages().in(i18n.French)

	r.onMessage(context.Background(), supportPing("m1", "corrige herrscher"))

	want := testMessages().sayIn(i18n.English, "discord.thread.public_denied", nil)
	if !sentTo(c, "c1", want) {
		t.Fatalf("sent = %+v, want the session's English %q", c.sent, want)
	}
}

func TestEphemeralRepliesInASessionChannelFollowTheInteractionLocale(t *testing.T) {
	tr := &recordingTransport{}
	s := interactionSlash(t, tr)
	r, ctrl, _ := boundRouter(t)
	ctrl.live["ch-c1"] = false
	sessionLanguageOf(ctrl, "c1", i18n.English)
	s.router, s.ctrl = r, ctrl
	ix := frenchInteraction()
	ix.ChannelID = "c1"

	if _, err := s.handleStop(context.Background(), ix); err != nil {
		t.Fatal(err)
	}
	requireReplies(t, tr, frenchReply(t, "discord.stop.none"))
}

func TestNotifyRendersInTheSessionLanguage(t *testing.T) {
	tr := &recordingTransport{}
	bot := dctl.New("t", "chan", dctl.WithHTTPClient(&http.Client{Transport: tr}), dctl.WithGlobalCommands())
	ctrl := newFakeCtrl()
	sessionLanguageOf(ctrl, "ch-1", i18n.French)
	g := NewGateway(discordClient{bot}, testRun(), testMessages(), testLog())
	g.langs = sessionLanguages{
		ctrl:  func() gateway.SessionControl { return ctrl },
		binds: newBindStore(filepath.Join(t.TempDir(), "router.json"), testLog()),
	}
	notice := contracts.Notice{Code: contracts.CodeSessionCreated, Args: []contracts.Arg{contracts.Text("Name", "alpha")}}

	if _, err := g.Notify(context.Background(), contracts.Conversation{ID: "ch-1"}, i18n.English, notice); err != nil {
		t.Fatal(err)
	}

	want, err := testMessages().in(i18n.French).notice(i18n.French, notice)
	if err != nil {
		t.Fatal(err)
	}
	got := tr.replies()
	if len(got) != 1 || !strings.Contains(got[0], want) {
		t.Fatalf("posted = %q, want the French notice %q", got, want)
	}
}

func TestSinkProgressSpeaksTheSessionLanguage(t *testing.T) {
	f := &fakeRender{}
	ctrl := newFakeCtrl()
	sessionLanguageOf(ctrl, "chanA", i18n.French)
	set := newSinks(testWiring(f), staticLevels(levelFull))
	set.langs = sessionLanguages{
		ctrl:  func() gateway.SessionControl { return ctrl },
		binds: newBindStore(filepath.Join(t.TempDir(), "router.json"), testLog()),
	}

	set.at("chanA").handle(contracts.Event{Body: contracts.ReplyEvent{Text: ""}})

	french := testMessages().in(i18n.French)
	want := withEmoji(french.head(headDone), french.say("discord.progress.done", nil))
	if got := f.postsTo("chanA"); len(got) != 1 || got[0] != want {
		t.Fatalf("posts = %q, want the French summary %q", got, want)
	}
}

type countingCtrl struct {
	*fakeCtrl

	calls int
}

func (c *countingCtrl) Sessions() []contracts.SessionInfo {
	c.calls++
	return c.fakeCtrl.Sessions()
}

func TestSessionLanguageIsResolvedOncePerTurn(t *testing.T) {
	f := &fakeRender{}
	ctrl := &countingCtrl{fakeCtrl: newFakeCtrl()}
	sessionLanguageOf(ctrl.fakeCtrl, "chanA", i18n.French)
	set := newSinks(testWiring(f), staticLevels(levelFull))
	set.langs = sessionLanguages{
		ctrl:  func() gateway.SessionControl { return ctrl },
		binds: newBindStore(filepath.Join(t.TempDir(), "router.json"), testLog()),
	}
	sink := set.at("chanA")

	sink.handle(contracts.Event{Body: contracts.HumanEvent{}})
	for range 20 {
		sink.handle(contracts.Event{Body: contracts.StatusTextEvent{Text: "Read"}})
		sink.handle(contracts.Event{Body: contracts.ChunkEvent{Text: "x"}})
	}
	sink.handle(contracts.Event{Body: contracts.ReplyEvent{Text: ""}})

	if ctrl.calls != 1 {
		t.Fatalf("Sessions() called %d times during one turn of 40 progress events, want exactly 1", ctrl.calls)
	}
}

func TestSessionLanguageChangedBetweenTurnsProgressFollows(t *testing.T) {
	f := &fakeRender{}
	ctrl := newFakeCtrl()
	sessionLanguageOf(ctrl, "chanA", i18n.French)
	set := newSinks(testWiring(f), staticLevels(levelFull))
	set.langs = sessionLanguages{
		ctrl:  func() gateway.SessionControl { return ctrl },
		binds: newBindStore(filepath.Join(t.TempDir(), "router.json"), testLog()),
	}
	sink := set.at("chanA")

	sink.handle(contracts.Event{Body: contracts.HumanEvent{}})
	sink.handle(contracts.Event{Body: contracts.ReplyEvent{Text: ""}})
	sessionLanguageOf(ctrl, "chanA", i18n.English)
	sink.handle(contracts.Event{Body: contracts.HumanEvent{}})
	sink.handle(contracts.Event{Body: contracts.ReplyEvent{Text: ""}})

	french := testMessages().in(i18n.French)
	english := testMessages().in(i18n.English)
	wantFrench := withEmoji(french.head(headDone), french.say("discord.progress.done", nil))
	wantEnglish := withEmoji(english.head(headDone), english.say("discord.progress.done", nil))
	if got := f.postsTo("chanA"); len(got) != 2 || got[0] != wantFrench || got[1] != wantEnglish {
		t.Fatalf("posts = %q, want the French summary %q then the English one %q", got, wantFrench, wantEnglish)
	}
}

func TestSessionLanguageRefreshedWhenANewHumanArrivesBeforeTheEnd(t *testing.T) {
	f := &fakeRender{}
	ctrl := newFakeCtrl()
	sessionLanguageOf(ctrl, "chanA", i18n.French)
	set := newSinks(testWiring(f), staticLevels(levelFull))
	set.langs = sessionLanguages{
		ctrl:  func() gateway.SessionControl { return ctrl },
		binds: newBindStore(filepath.Join(t.TempDir(), "router.json"), testLog()),
	}
	sink := set.at("chanA")

	sink.handle(contracts.Event{Body: contracts.HumanEvent{}})
	sink.handle(contracts.Event{Body: contracts.ChunkEvent{Text: "x"}})
	sessionLanguageOf(ctrl, "chanA", i18n.English)
	sink.handle(contracts.Event{Body: contracts.HumanEvent{}})
	sink.handle(contracts.Event{Body: contracts.ReplyEvent{Text: ""}})

	english := testMessages().in(i18n.English)
	want := withEmoji(english.head(headDone), english.say("discord.progress.done", nil))
	if got := f.postsTo("chanA"); len(got) != 1 || got[0] != want {
		t.Fatalf("posts = %q, want the English summary %q after a new human before the end", got, want)
	}
}

func TestSessionLanguageCountStaysOnePerTurnAcrossTurns(t *testing.T) {
	f := &fakeRender{}
	ctrl := &countingCtrl{fakeCtrl: newFakeCtrl()}
	sessionLanguageOf(ctrl.fakeCtrl, "chanA", i18n.French)
	set := newSinks(testWiring(f), staticLevels(levelFull))
	set.langs = sessionLanguages{
		ctrl:  func() gateway.SessionControl { return ctrl },
		binds: newBindStore(filepath.Join(t.TempDir(), "router.json"), testLog()),
	}
	sink := set.at("chanA")

	for range 3 {
		sink.handle(contracts.Event{Body: contracts.HumanEvent{}})
		for range 10 {
			sink.handle(contracts.Event{Body: contracts.StatusTextEvent{Text: "Read"}})
		}
		sink.handle(contracts.Event{Body: contracts.ReplyEvent{Text: ""}})
	}

	if ctrl.calls != 3 {
		t.Fatalf("Sessions() called %d times over three turns, want exactly 1 per turn (3)", ctrl.calls)
	}
}
