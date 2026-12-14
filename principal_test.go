package discord

import (
	"context"
	"errors"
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
	requireNoError(t, r.binds.SetRepo("c1", "local:herrscher"))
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

type fakeMembers struct {
	roles []string
	err   error
	calls int
}

func (f *fakeMembers) Get(_ context.Context, _, _ string) (*dctl.GuildMember, error) {
	f.calls++
	if f.err != nil {
		return nil, f.err
	}
	return &dctl.GuildMember{Roles: f.roles}, nil
}

func TestRoleGroupsNameEachRoleOfTheGuild(t *testing.T) {
	got := roleGroups("g1", []string{"r1", "r2"})
	want := []string{"discord-role:g1:r1", "discord-role:g1:r2"}
	if !slices.Equal(got, want) {
		t.Fatalf("roleGroups = %q, want %q", got, want)
	}
}

func TestRoleGroupsAreEmptyOutsideAGuild(t *testing.T) {
	if got := roleGroups("", []string{"r1"}); got != nil {
		t.Fatalf("roleGroups in a DM = %q, want none", got)
	}
	if got := roleGroups("g1", nil); got != nil {
		t.Fatalf("roleGroups without roles = %q, want none", got)
	}
}

func TestGuildMessageCarriesTheMemberRoles(t *testing.T) {
	msg := messageCreate{GuildID: "g1", Author: dctl.Author{ID: "u1"}, Member: &guildMember{Roles: []string{"r1"}}}
	ctx := messagePrincipal(context.Background(), msg)
	if got := contracts.PrincipalFrom(ctx); got != "discord:u1" {
		t.Fatalf("principal = %q", got)
	}
	if got := contracts.PrincipalGroupsFrom(ctx); !slices.Equal(got, []string{"discord-role:g1:r1"}) {
		t.Fatalf("groups = %q", got)
	}
}

func TestDirectMessageCarriesNoGroups(t *testing.T) {
	msg := messageCreate{Author: dctl.Author{ID: "u1"}, Member: &guildMember{Roles: []string{"r1"}}}
	ctx := messagePrincipal(context.Background(), msg)
	if got := contracts.PrincipalFrom(ctx); got != "discord:u1" {
		t.Fatalf("principal = %q", got)
	}
	if got := contracts.PrincipalGroupsFrom(ctx); got != nil {
		t.Fatalf("groups in a DM = %q, want none", got)
	}
}

func TestGuildInteractionReadsTheMemberRoles(t *testing.T) {
	members := &fakeMembers{roles: []string{"r9"}}
	s := &slash{log: testLog(), members: members}
	interaction := dctl.Interaction{GuildID: "g1", Member: dctl.Member{User: dctl.Author{ID: "u1"}}}
	ctx := s.interactionPrincipal(context.Background(), interaction)
	if got := contracts.PrincipalFrom(ctx); got != "discord:u1" {
		t.Fatalf("principal = %q", got)
	}
	if got := contracts.PrincipalGroupsFrom(ctx); !slices.Equal(got, []string{"discord-role:g1:r9"}) {
		t.Fatalf("groups = %q", got)
	}
	if members.calls != 1 {
		t.Fatalf("member lookups = %d, want 1", members.calls)
	}
}

func TestFailedMemberLookupKeepsThePrincipalWithoutGroups(t *testing.T) {
	s := &slash{log: testLog(), members: &fakeMembers{err: errors.New("unavailable")}}
	interaction := dctl.Interaction{GuildID: "g1", Member: dctl.Member{User: dctl.Author{ID: "u1"}}}
	ctx := s.interactionPrincipal(context.Background(), interaction)
	if got := contracts.PrincipalFrom(ctx); got != "discord:u1" {
		t.Fatalf("principal = %q", got)
	}
	if got := contracts.PrincipalGroupsFrom(ctx); got != nil {
		t.Fatalf("groups after a failed lookup = %q, want none", got)
	}
}

func TestDirectInteractionSkipsTheMemberLookup(t *testing.T) {
	members := &fakeMembers{roles: []string{"r9"}}
	s := &slash{log: testLog(), members: members}
	interaction := dctl.Interaction{User: dctl.Author{ID: "u1"}}
	ctx := s.interactionPrincipal(context.Background(), interaction)
	if got := contracts.PrincipalGroupsFrom(ctx); got != nil {
		t.Fatalf("groups in a DM = %q, want none", got)
	}
	if members.calls != 0 {
		t.Fatalf("member lookups in a DM = %d, want 0", members.calls)
	}
}
