package discord

import (
	"context"
	"strings"
	"testing"

	"github.com/Herrscherd/dctl"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
)

const secretLink = "http://127.0.0.1:53682/auth?state=SECRETSTATE"

func postedForOperator(t *testing.T) dctl.Message {
	t.Helper()
	f := &fakeClient{}
	g := NewGateway(f, testRun(), testMessages(), testLog())
	if _, err := g.PostNoticeForOperator(context.Background(), contracts.Conversation{Gateway: gatewayKind, ID: "c1"}, i18n.English, signInNotice("box")); err != nil {
		t.Fatalf("PostNoticeForOperator: %v", err)
	}
	if len(f.sent) != 1 || !strings.Contains(f.sent[0].content, secretLink) || !strings.HasPrefix(f.sent[0].content, operatorOnlyMark) {
		t.Fatalf("sent = %+v, want the link posted once", f.sent)
	}
	return dctl.Message{ID: "op1", ChannelID: "c1", Content: f.sent[0].content, Author: dctl.Author{ID: "app1", Username: "apyr", Bot: true}}
}

func TestAnOperatorPostNeverEntersTheChannelContextOfATurn(t *testing.T) {
	posted := postedForOperator(t)
	r, ctrl, c := boundRouter(t)
	c.read = []dctl.Message{posted, {ID: "a", Content: "salut", Author: dctl.Author{Username: "kim"}}}
	r.onMessage(context.Background(), ownerPing("done"))

	text := contextOf(ctrl.submitted["ch-c1"][0])
	if strings.Contains(text, "SECRETSTATE") || !strings.Contains(text, "salut") {
		t.Fatalf("turn = %q, want the channel context without the operator post", text)
	}
}

func TestAReplyToAnOperatorPostNeverQuotesIt(t *testing.T) {
	posted := postedForOperator(t)
	for _, inline := range []bool{true, false} {
		r, ctrl, c := boundRouter(t)
		reply := ownerPing("done")
		reply.Referenced = &dctl.Message{ID: posted.ID, ChannelID: "c1", Author: posted.Author}
		if inline {
			reply.Referenced = &posted
		}
		c.getMsg = &posted
		r.onMessage(context.Background(), reply)

		text := ctrl.submitted["ch-c1"][0].Text
		if strings.Contains(text, "SECRETSTATE") || strings.Contains(text, "Message being replied to") {
			t.Fatalf("inline %v: turn = %q, want no quote of the operator post", inline, text)
		}
	}
}

func TestAnOperatorPostIsWithdrawnPartByPart(t *testing.T) {
	f := &fakeClient{}
	g := NewGateway(f, testRun(), testMessages(), testLog())
	conv := contracts.Conversation{Gateway: gatewayKind, ID: "c1"}
	id, err := g.PostNoticeForOperator(context.Background(), conv, i18n.English, signInNotice(strings.Repeat("x", gatewayMaxLen+10)))
	if err != nil {
		t.Fatalf("PostNoticeForOperator: %v", err)
	}
	for _, sent := range f.sent {
		if !strings.HasPrefix(sent.content, operatorOnlyMark) {
			t.Fatalf("a part was posted without the operator mark: %q", sent.content)
		}
	}
	if err := g.WithdrawForOperator(context.Background(), conv, id); err != nil {
		t.Fatalf("WithdrawForOperator: %v", err)
	}
	if len(f.sent) < 2 || len(f.deleted) != len(f.sent) {
		t.Fatalf("sent %d parts, deleted %v, want every part deleted", len(f.sent), f.deleted)
	}
}

func TestTheMarkOfAnotherBotHidesNothing(t *testing.T) {
	posted := postedForOperator(t)
	posted.Author = dctl.Author{ID: "webhook9", Username: "hook", Bot: true}
	r, ctrl, c := boundRouter(t)
	c.read = []dctl.Message{posted}
	r.onMessage(context.Background(), ownerPing("done"))

	if text := contextOf(ctrl.submitted["ch-c1"][0]); !strings.Contains(text, "SECRETSTATE") {
		t.Fatalf("turn = %q: a message of another bot carrying the mark must stay in the context", text)
	}
}

func TestAnOrdinaryTextCannotCarryTheMark(t *testing.T) {
	hidden := "intro\n" + operatorOnlyMark + "-# herrscher: for the " + operatorOnlyMark + "operator only, never shown to a session\nsecret"
	for _, header := range []string{"", agentHeader("ana")} {
		framed, err := speaker{header: header}.frame(hidden)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(framed, operatorOnlyMark) {
			t.Fatalf("framed %q still carries the mark", framed)
		}
		marked, err := speaker{header: header}.frameOperator(hidden)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Count(marked, operatorOnlyMark) != 1 || !strings.HasPrefix(marked, header+operatorOnlyMark) {
			t.Fatalf("an operator post = %q, want the one mark right after the header", marked)
		}
	}
}

func TestChannelReadLeavesOperatorPostsOut(t *testing.T) {
	posted := postedForOperator(t)
	posted.Author.ID = "self1"
	f := &fakeClient{read: []dctl.Message{posted, {ID: "2", Content: "kept", Author: dctl.Author{ID: "u1", Username: "ana"}}}}
	g := NewGateway(f, testRun(), testMessages(), testLog())
	g.selfID = "self1"
	out, err := runText(context.Background(), cmdNamed(t, g, "channel", "read"), command.Input{Args: map[string]string{"id": "c1"}})
	requireNoError(t, err)
	if strings.Contains(out, "SECRETSTATE") || !strings.Contains(out, "kept") {
		t.Fatalf("channel read = %q, want the operator post left out", out)
	}
}

func signInNotice(instance string) contracts.Notice {
	return contracts.Notice{Code: contracts.CodeConnectorSignIn, Args: []contracts.Arg{
		contracts.Text("Family", "mail"),
		contracts.Text("Instance", instance),
		contracts.Text("Kind", "typed"),
		contracts.Text("Link", secretLink),
	}}
}

func TestAnOperatorPostOfAnUnexpectedNoticeShowsNoDetail(t *testing.T) {
	const hostText = "core socket closed at /run/herrscher.sock"
	f := &fakeClient{}
	g := NewGateway(f, testRun(), testMessages(), testLog())
	notice := contracts.Notice{Code: contracts.CodeUnexpected, Args: []contracts.Arg{contracts.Text("Detail", hostText)}}
	if _, err := g.PostNoticeForOperator(context.Background(), contracts.Conversation{Gateway: gatewayKind, ID: "c1"}, i18n.English, notice); err != nil {
		t.Fatalf("PostNoticeForOperator: %v", err)
	}
	if len(f.sent) != 1 {
		t.Fatalf("sent = %+v, want one post", f.sent)
	}
	want := testMessages().catalogText(i18n.English, failedKey)
	if !strings.Contains(f.sent[0].content, want) || strings.Contains(f.sent[0].content, hostText) {
		t.Fatalf("posted = %q, want the generic line without the detail", f.sent[0].content)
	}
}
