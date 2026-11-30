package discord

import (
	"context"
	"strings"
	"testing"

	"github.com/Herrscherd/dctl"
	contracts "github.com/Herrscherd/herrscher-contracts"
)

const secretLink = "http://127.0.0.1:53682/auth?state=SECRETSTATE"

func operatorPost(t *testing.T) dctl.Message {
	t.Helper()
	f := &fakeClient{}
	g := NewGateway(f, testRun(), testMessages(), testLog())
	if _, err := g.PostForOperator(context.Background(), contracts.Conversation{Gateway: gatewayKind, ID: "c1"}, "open "+secretLink+" to sign in"); err != nil {
		t.Fatalf("PostForOperator: %v", err)
	}
	if len(f.sent) != 1 || !strings.Contains(f.sent[0].content, secretLink) {
		t.Fatalf("sent = %+v, want the link posted once", f.sent)
	}
	return dctl.Message{ID: "op1", ChannelID: "c1", Content: f.sent[0].content, Author: dctl.Author{ID: "app1", Username: "apyr", Bot: true}}
}

func TestAnOperatorPostNeverEntersTheChannelContextOfATurn(t *testing.T) {
	posted := operatorPost(t)
	r, ctrl, c := boundRouter(t)
	c.read = []dctl.Message{posted, {ID: "a", Content: "salut", Author: dctl.Author{Username: "kim"}}}
	r.onMessage(context.Background(), ownerPing("done"))

	text := ctrl.submitted["ch-c1"][0].Text
	if strings.Contains(text, "SECRETSTATE") || !strings.Contains(text, "salut") {
		t.Fatalf("turn = %q, want the channel context without the operator post", text)
	}
}

func TestAReplyToAnOperatorPostNeverQuotesIt(t *testing.T) {
	posted := operatorPost(t)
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
	id, err := g.PostForOperator(context.Background(), conv, strings.Repeat("x", gatewayMaxLen+10))
	if err != nil {
		t.Fatalf("PostForOperator: %v", err)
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
