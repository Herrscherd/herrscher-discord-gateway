package discord

import (
	"context"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestTheGatewayDeclaresItsOwnerAsADiscordIdentity(t *testing.T) {
	if got := contracts.OwnerIdentityOf(contracts.Degrade(&Gateway{owner: "42"})); got != "discord:42" {
		t.Fatalf("OwnerIdentityOf = %q, want discord:42", got)
	}
	if got := contracts.OwnerIdentityOf(&Gateway{}); got != "" {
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

func TestARefusedPickShowsTheHostReason(t *testing.T) {
	r, ctrl, _ := newTestRouter(t)
	requireNoError(t, r.binds.Bind("c1", "ch-c1"))
	if msg := r.onChoicePick(context.Background(), "c1", "u7", true, "yes"); msg != errNoPendingPick.Error() {
		t.Fatalf("pick on a session with nothing pending = %q, want the host reason", msg)
	}
	if len(ctrl.picked) != 0 {
		t.Fatalf("picked = %v, want nothing", ctrl.picked)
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
