package discord

import (
	"context"
	"slices"
	"testing"

	"github.com/Herrscherd/dctl"
	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestPrincipalOfNamesTheCallerInAGuildAndInADM(t *testing.T) {
	guild := dctl.Interaction{Member: dctl.Member{User: dctl.Author{ID: "1234"}}}
	if got := principalOf(guild); got != "discord:1234" {
		t.Fatalf("guild principal = %q, want discord:1234", got)
	}
	dm := dctl.Interaction{User: dctl.Author{ID: "1234"}}
	if got := principalOf(dm); got != "discord:1234" {
		t.Fatalf("DM principal = %q, want discord:1234", got)
	}
}

func TestPrincipalOfNamesNobodyWhenThereIsNoUser(t *testing.T) {
	if got := principalOf(dctl.Interaction{}); got != "" {
		t.Fatalf("principal = %q, want nothing", got)
	}
}

func TestAnInteractionNamesItsCallerToTheCore(t *testing.T) {
	r, ctrl, _ := newTestRouter(t)
	ctrl.repos = []contracts.RepoRef{{Name: "herrscher", Local: true}}
	r.onMessage(context.Background(), ownerPing("fix it"))
	s := &slash{log: testLog(), msgs: testMessages(), router: r, comp: &fakeAcker{}, allow: testAllowStore(t)}

	s.onInteraction(context.Background(), dctl.Interaction{
		Type:      dctl.InteractionComponent,
		ChannelID: "c1",
		Member:    dctl.Member{User: dctl.Author{ID: "owner1"}},
		Data:      dctl.InteractionData{CustomID: BindCustomID("c1"), Values: []string{"local:herrscher"}},
	})

	if !slices.Equal(ctrl.principals, []string{"discord:owner1", "discord:owner1"}) {
		t.Fatalf("principals = %v, want the session created and the ping replayed as discord:owner1", ctrl.principals)
	}
}

func TestMessagePrincipalNamesItsAuthorOrNobody(t *testing.T) {
	if got := principalOfAuthor(messageCreate{Author: dctl.Author{ID: "u7"}}); got != "discord:u7" {
		t.Fatalf("principal = %q, want discord:u7", got)
	}
	if got := principalOfAuthor(messageCreate{}); got != "" {
		t.Fatalf("principal = %q, want nothing", got)
	}
}

func TestAMessageNamesItsAuthorToTheCoreWhenItOpensASession(t *testing.T) {
	r, ctrl, _ := newTestRouter(t)
	r.acl.users = idSet{"u7": true}
	ctrl.repos = []contracts.RepoRef{{Name: "herrscher", Local: true}}
	m := ownerPing("le bug d'auth de herrscher, tu vois ?")
	m.Author = dctl.Author{ID: "u7", Username: "leo"}

	r.onMessage(context.Background(), m)

	if len(ctrl.created) != 1 {
		t.Fatalf("created = %+v, want one session", ctrl.created)
	}
	if !slices.Equal(ctrl.principals, []string{"discord:u7", "discord:u7"}) {
		t.Fatalf("principals = %v, want the session created and the ping sent as discord:u7", ctrl.principals)
	}
}

func TestAMessageNamesItsAuthorToTheCoreWhenItIsSentToASession(t *testing.T) {
	r, ctrl, _ := newTestRouter(t)
	ctrl.live["ch-c1"] = true
	requireNoError(t, r.binds.Bind("c1", "ch-c1"))
	r.acl.users = idSet{"u7": true}
	m := ownerPing("another one")
	m.Author = dctl.Author{ID: "u7", Username: "leo"}

	r.onMessage(context.Background(), m)

	if !slices.Equal(ctrl.principals, []string{"discord:u7"}) {
		t.Fatalf("principals = %v, want the send checked as discord:u7", ctrl.principals)
	}
}
