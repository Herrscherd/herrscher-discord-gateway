package discord

import (
	"context"
	"strings"
	"testing"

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
