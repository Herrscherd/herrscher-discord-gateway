package discord

import (
	"context"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher-contracts/i18n"
)

func TestTheGatewayDeclaresItsOwnerAsADiscordIdentity(t *testing.T) {
	if got := gateway.OwnerIdentityOf(gateway.Degrade(&Gateway{owner: "42"})); got != "discord:42" {
		t.Fatalf("OwnerIdentityOf = %q, want discord:42", got)
	}
	if got := gateway.OwnerIdentityOf(&Gateway{}); got != "" {
		t.Fatalf("OwnerIdentityOf without an owner = %q, want empty", got)
	}
}

func TestAChoicePickReachesTheHostAsTheMemberWhoClicked(t *testing.T) {
	r, ctrl, _ := newTestRouter(t)
	ctrl.live["ch-c1"] = true
	requireNoError(t, r.binds.Bind("c1", "ch-c1"))
	ctx := contracts.WithPrincipal(context.Background(), "discord:u7")
	if msg := r.onChoicePick(ctx, "c1", "u7", true, "yes"); msg != "" {
		t.Fatalf("pick = %q, want it to land", msg)
	}
	if len(ctrl.principals) != 1 || ctrl.principals[0] != "discord:u7" {
		t.Fatalf("principals = %v, want the pick checked as discord:u7", ctrl.principals)
	}
}

func TestARefusedPickShowsALocalisedRefusalNotTheHostText(t *testing.T) {
	r, ctrl, _ := newTestRouter(t)
	requireNoError(t, r.binds.Bind("c1", "ch-c1"))
	msg := r.onChoicePick(context.Background(), "c1", "u7", true, "yes")
	if want := testMessages().say("discord.choice.refused", nil); msg != want {
		t.Fatalf("pick on a session with nothing pending = %q, want %q", msg, want)
	}
	if len(ctrl.picked) != 0 {
		t.Fatalf("picked = %v, want nothing", ctrl.picked)
	}
}

func TestARefusedPickIsWordedInTheSessionLanguage(t *testing.T) {
	r, ctrl, _ := newTestRouter(t)
	ctrl.sessions = []contracts.SessionInfo{{Name: "demo", ChannelID: "c1", Language: i18n.French}}
	requireNoError(t, r.binds.Bind("c1", "ch-c1"))
	msg := r.onChoicePick(context.Background(), "c1", "u7", true, "yes")
	if want := testMessages().in(i18n.French).say("discord.choice.refused", nil); msg != want {
		t.Fatalf("refused pick in French = %q, want %q", msg, want)
	}
	if msg == errNoPendingPick.Error() {
		t.Fatalf("refused pick = %q, want no host English text", msg)
	}
}

func TestARefusedPickWithATypedNoticeShowsItsReason(t *testing.T) {
	r, ctrl, _ := newTestRouter(t)
	ctrl.live["ch-c1"] = true
	ctrl.dispatchErr = contracts.AccessRefused("probe reason")
	requireNoError(t, r.binds.Bind("c1", "ch-c1"))
	if msg := r.onChoicePick(context.Background(), "c1", "u7", true, "yes"); !strings.Contains(msg, "probe reason") {
		t.Fatalf("refused pick with a typed notice = %q, want the typed reason", msg)
	}
}

func TestAPickedValueThatLooksLikeAFlagReachesTheHostWhole(t *testing.T) {
	r, ctrl, _ := newTestRouter(t)
	ctrl.live["ch-c1"] = true
	requireNoError(t, r.binds.Bind("c1", "ch-c1"))
	if msg := r.onChoicePick(context.Background(), "c1", "u7", true, "--force"); msg != "" {
		t.Fatalf("pick = %q, want it to land", msg)
	}
	if got := ctrl.picked["ch-c1"]; len(got) != 1 || got[0] != "--force" {
		t.Fatalf("picked = %v, want --force delivered whole", ctrl.picked)
	}
}

func TestARefusedPickWithAnUnexpectedNoticeShowsTheGenericRefusal(t *testing.T) {
	const hostText = "session.refused: the host refused this pick in english"
	r, ctrl, _ := newTestRouter(t)
	ctrl.live["ch-c1"] = true
	ctrl.dispatchErr = refusedSendError{notice: contracts.Notice{
		Code: contracts.CodeUnexpected, Args: []contracts.Arg{contracts.Text("Detail", hostText)},
	}}
	requireNoError(t, r.binds.Bind("c1", "ch-c1"))
	msg := r.onChoicePick(context.Background(), "c1", "u7", true, "yes")
	if strings.Contains(msg, hostText) {
		t.Fatalf("refused pick = %q, want no host text", msg)
	}
	if want := testMessages().say("discord.choice.refused", nil); msg != want {
		t.Fatalf("refused pick = %q, want %q", msg, want)
	}
}
