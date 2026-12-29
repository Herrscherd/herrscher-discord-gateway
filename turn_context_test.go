package discord

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/Herrscherd/dctl"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
)

type placedClient struct{ *fakeClient }

func (placedClient) PlaceNames(context.Context, string) (placeNames, error) {
	return placeNames{server: "herrscher", room: "general"}, nil
}

func contextOf(in gateway.Inbound) string {
	if in.Context == nil {
		return ""
	}
	var lines []string
	for _, m := range in.Context.Recent {
		lines = append(lines, m.Author+": "+m.Text)
	}
	if q := in.Context.Quoted; q != nil {
		lines = append(lines, q.Author+": "+q.Text)
	}
	return strings.Join(lines, "\n")
}

func TestTurnPlaceNamesTheServerAndTheRoom(t *testing.T) {
	r, ctrl, c := newTestRouter(t)
	r.c = placedClient{c}
	ctrl.live["ch-c1"] = true
	if err := r.binds.Bind("c1", "ch-c1"); err != nil {
		t.Fatal(err)
	}
	m := ownerPing("hello")
	m.GuildID = "g1"
	r.onMessage(context.Background(), m)

	got := ctrl.submitted["ch-c1"][0].Context.Place
	want := contracts.TurnPlace{Platform: "Discord", PlatformKind: "discord", Server: "herrscher", Room: "general", RoomKind: contracts.RoomChannel}
	if got != want {
		t.Fatalf("place = %+v, want %+v", got, want)
	}
}

func TestTurnPlaceOfADirectMessageHasNoRoomName(t *testing.T) {
	r, ctrl, _ := newTestRouter(t)
	ctrl.live["ch-c1"] = true
	if err := r.binds.Bind("c1", "ch-c1"); err != nil {
		t.Fatal(err)
	}
	r.onMessage(context.Background(), ownerPing("hello"))

	got := ctrl.submitted["ch-c1"][0].Context.Place
	if got.Server != "" || got.Room != "" || got.RoomKind != contracts.RoomDirect || got.Platform != "Discord" {
		t.Fatalf("place = %+v, want the platform and a direct room only", got)
	}
}

func TestRoomKindFollowsTheChatType(t *testing.T) {
	cases := map[chatKind]string{
		chatDM:      contracts.RoomDirect,
		chatThread:  contracts.RoomThread,
		chatChannel: contracts.RoomChannel,
	}
	for chat, want := range cases {
		if got := roomKindOf(chat); got != want {
			t.Fatalf("roomKindOf(%d) = %q, want %q", chat, got, want)
		}
	}
}

func TestOfferedCapabilitiesFollowTheWiring(t *testing.T) {
	if got := (&Gateway{}).offeredCapabilities(); !slices.Equal(got, []string{capabilityReactions}) {
		t.Fatalf("bare gateway offers %v, want reactions only", got)
	}
	wired := &Gateway{dms: newDMChannels("token", "http://dm.invalid", nil), sinks: &sinks{}}
	want := []string{capabilityDM, capabilityQuiet, capabilityReactions}
	if got := wired.offeredCapabilities(); !slices.Equal(got, want) {
		t.Fatalf("wired gateway offers %v, want %v", got, want)
	}
}

type partialPlaceClient struct{ *fakeClient }

func (partialPlaceClient) PlaceNames(context.Context, string) (placeNames, error) {
	return placeNames{room: "general"}, errors.New("guild read failed")
}

func TestAFailedServerReadStillNamesTheRoom(t *testing.T) {
	r, ctrl, c := newTestRouter(t)
	r.c = partialPlaceClient{c}
	ctrl.live["ch-c1"] = true
	if err := r.binds.Bind("c1", "ch-c1"); err != nil {
		t.Fatal(err)
	}
	m := ownerPing("hello")
	m.GuildID = "g1"
	r.onMessage(context.Background(), m)

	got := ctrl.submitted["ch-c1"][0].Context.Place
	if got.Room != "general" || got.Server != "" {
		t.Fatalf("place = %+v, want the room kept and no server", got)
	}
}

func TestAnEmptyQuoteIsNeverWritten(t *testing.T) {
	r, _, _ := newTestRouter(t)
	turn := r.turnContext(context.Background(), ownerPing("hello"), &dctl.Message{Author: dctl.Author{Username: "apyr"}}, nil, false)
	if turn.Quoted != nil {
		t.Fatalf("quoted = %+v, want none for a reference with no text", turn.Quoted)
	}
}
