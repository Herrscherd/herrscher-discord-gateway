package discord

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/Herrscherd/dctl"
	contracts "github.com/Herrscherd/herrscher-contracts"
)

type refusedSendError struct {
	notice contracts.Notice
}

func (e refusedSendError) Error() string            { return "send refused" }
func (e refusedSendError) Notice() contracts.Notice { return e.notice }

func sessionLimitRefusal() refusedSendError {
	return refusedSendError{notice: contracts.Notice{Code: contracts.CodeSessionLimit, Args: []contracts.Arg{contracts.Count(2)}}}
}

func TestARefusedSendIsSaidInTheChannelAndTheBindingStands(t *testing.T) {
	r, ctrl, c := newTestRouter(t)
	ctrl.live["ch-c1"] = true
	requireNoError(t, r.binds.Bind("c1", "ch-c1"))
	ctrl.sendErr = sessionLimitRefusal()

	r.onMessage(context.Background(), ownerPing("another one"))

	if len(ctrl.submitted["ch-c1"]) != 0 {
		t.Fatalf("submitted = %+v, want the refused message not delivered", ctrl.submitted)
	}
	if len(c.menus) != 0 || len(ctrl.created) != 0 {
		t.Fatalf("a refused send re-asked the repo or opened a session: menus=%+v created=%+v", c.menus, ctrl.created)
	}
	if r.binds.Session("c1") != "ch-c1" {
		t.Fatalf("binding = %q, want the refusal to keep it", r.binds.Session("c1"))
	}
	if len(c.sent) != 1 || c.sent[0].channel != "c1" || !strings.Contains(c.sent[0].content, "session limit reached") {
		t.Fatalf("sent = %+v, want the refusal said in the channel", c.sent)
	}
}

func TestARefusedBufferedMessageIsSaidInTheChannelAndTheBindingStands(t *testing.T) {
	r, ctrl, _, f := newTestRouterRendering(t)
	ctrl.repos = []contracts.RepoRef{{Name: "herrscher", Local: true}}
	r.onMessage(context.Background(), ownerPing("fix the login bug"))
	ctrl.sendErr = sessionLimitRefusal()

	r.onBindPick(context.Background(), "c1", "", "local:herrscher")

	if len(ctrl.created) != 1 {
		t.Fatalf("created = %+v, want one session", ctrl.created)
	}
	if r.binds.Session("c1") != ctrl.created[0].Name {
		t.Fatalf("binding = %q, want %q kept after the refused replay", r.binds.Session("c1"), ctrl.created[0].Name)
	}
	if len(f.posts) != 1 || !strings.Contains(f.posts[0], "session limit reached") {
		t.Fatalf("posts = %q, want the refusal said in the channel", f.posts)
	}
}

var errCoreSocket = errors.New("dial unix /run/core.sock: connection refused")

func TestASendFailureWithoutANoticeKeepsItsDetailOutOfTheChannel(t *testing.T) {
	r, ctrl, c := newTestRouter(t)
	ctrl.live["ch-c1"] = true
	requireNoError(t, r.binds.Bind("c1", "ch-c1"))
	ctrl.sendErr = errCoreSocket

	r.onMessage(context.Background(), ownerPing("another one"))

	if len(c.sent) != 1 || strings.Contains(c.sent[0].content, "dial unix") || !strings.Contains(c.sent[0].content, "could not pass your message") {
		t.Fatalf("sent = %+v, want the generic text without the core's detail", c.sent)
	}
}

func TestACreateFailureWithoutANoticeKeepsItsDetailOutOfTheReply(t *testing.T) {
	r, ctrl, _ := newTestRouter(t)
	ctrl.repos = []contracts.RepoRef{{Name: "herrscher", Local: true}}
	r.onMessage(context.Background(), ownerPing("fix the login bug"))
	ctrl.createErr = errCoreSocket

	reply := r.onBindPick(context.Background(), "c1", "", "local:herrscher")

	if strings.Contains(reply, "dial unix") || !strings.Contains(reply, "could not open the session") {
		t.Fatalf("reply = %q, want the generic text without the core's detail", reply)
	}
}

func TestARefusedBotMessageIsNotAnsweredInTheChannel(t *testing.T) {
	r, ctrl, c := newTestRouter(t)
	ctrl.live["ch-c1"] = true
	requireNoError(t, r.binds.Bind("c1", "ch-c1"))
	r.acl.users = idSet{"bot2": true}
	r.acl.bots = botsAll
	ctrl.sendErr = sessionLimitRefusal()
	m := ownerPing("ping from another bot")
	m.Author = dctl.Author{ID: "bot2", Username: "bot2", Bot: true}

	r.onMessage(context.Background(), m)

	if len(ctrl.principals) != 1 {
		t.Fatalf("principals = %v, want the bot message sent to the core", ctrl.principals)
	}
	if len(c.sent) != 0 {
		t.Fatalf("sent = %+v, want a bot's refusal kept out of the channel", c.sent)
	}
	if r.binds.Session("c1") != "ch-c1" {
		t.Fatalf("binding = %q, want the refusal to keep it", r.binds.Session("c1"))
	}
}

func TestAnUnexpectedNoticeKeepsItsDetailOutOfTheChannel(t *testing.T) {
	r, ctrl, c := newTestRouter(t)
	ctrl.live["ch-c1"] = true
	requireNoError(t, r.binds.Bind("c1", "ch-c1"))
	ctrl.sendErr = refusedSendError{notice: contracts.Notice{Code: contracts.CodeUnexpected, Args: []contracts.Arg{contracts.Text("Detail", errCoreSocket.Error())}}}

	r.onMessage(context.Background(), ownerPing("another one"))

	if len(c.sent) != 1 || strings.Contains(c.sent[0].content, "dial unix") || !strings.Contains(c.sent[0].content, "could not pass your message") {
		t.Fatalf("sent = %+v, want the generic text without the core's detail", c.sent)
	}
}

func TestARefusedBufferedBotMessageIsNotAnsweredInTheChannel(t *testing.T) {
	r, ctrl, _, f := newTestRouterRendering(t)
	ctrl.repos = []contracts.RepoRef{{Name: "herrscher", Local: true}}
	r.acl.users = idSet{"bot2": true}
	r.acl.bots = botsAll
	m := ownerPing("ping from another bot")
	m.Author = dctl.Author{ID: "bot2", Username: "bot2", Bot: true}
	r.onMessage(context.Background(), m)
	ctrl.sendErr = sessionLimitRefusal()

	r.onBindPick(context.Background(), "c1", "", "local:herrscher")

	if len(f.posts) != 0 {
		t.Fatalf("posts = %q, want a bot's refusal kept out of the channel", f.posts)
	}
}

func TestABufferedMessageIsReplayedAsItsAuthorNotAsTheOneWhoPicked(t *testing.T) {
	r, ctrl, _ := newTestRouter(t)
	ctrl.repos = []contracts.RepoRef{{Name: "herrscher", Local: true}}
	r.onMessage(context.Background(), ownerPing("fix the login bug"))
	ctrl.principals = nil

	r.onBindPick(contracts.WithPrincipal(context.Background(), "discord:picker"), "c1", "", "local:herrscher")

	if len(ctrl.principals) != 2 || ctrl.principals[0] != "discord:picker" || ctrl.principals[1] != "discord:owner1" {
		t.Fatalf("principals = %v, want the session opened by the picker and the message sent as its author", ctrl.principals)
	}
}

func TestAnAccessRefusalIsSaidWithTheReasonTheCoreGave(t *testing.T) {
	r, ctrl, c := newTestRouter(t)
	ctrl.live["ch-c1"] = true
	requireNoError(t, r.binds.Bind("c1", "ch-c1"))
	ctrl.sendErr = contracts.AccessRefused("this session belongs to sam, link your account to talk to it @everyone")

	r.onMessage(context.Background(), ownerPing("another one"))

	if len(c.sent) != 1 || !strings.Contains(c.sent[0].content, "this session belongs to sam, link your account to talk to it") || strings.Contains(c.sent[0].content, "unexpected") || strings.Contains(c.sent[0].content, "@everyone") {
		t.Fatalf("sent = %+v, want the core's reason said as a refusal", c.sent)
	}
}
