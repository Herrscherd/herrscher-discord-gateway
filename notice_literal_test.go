package discord

import (
	"context"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
)

func TestAgentEnvRequestReasonReachesTheChatAsLiteralText(t *testing.T) {
	const reason = "pour *lire* \\ @everyone <@123> `x` [lien](https://a.test)"
	f := &fakeClient{}
	g := NewGateway(f, testRun(), testMessages(), testLog())
	conv := contracts.Conversation{Gateway: gatewayKind, ID: "c1"}
	notice := contracts.Notice{Code: contracts.CodeSelfToolsEnvRequested, Args: []contracts.Arg{contracts.Text("Key", "API_TOKEN"), contracts.Text("Reason", reason)}}
	if _, err := g.Notify(context.Background(), conv, i18n.English, notice); err != nil {
		t.Fatalf("Notify: %v", err)
	}
	if len(f.sent) != 1 {
		t.Fatalf("sent %d messages, want 1", len(f.sent))
	}
	content := f.sent[0].content
	if want := neutralise(reason); !strings.Contains(content, want) {
		t.Errorf("content %q does not carry the agent reason as literal text %q", content, want)
	}
	for _, raw := range []string{"@everyone", "<@123>", "`x`", "[lien](", "*lire*"} {
		if strings.Contains(content, raw) {
			t.Errorf("raw %q survives in %q", raw, content)
		}
	}
}
