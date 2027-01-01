package discord

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/gateway"
)

const (
	placeChannelsJSON = `[{"id":"101","name":"general","type":0},{"id":"102","name":"Annonces","type":5},{"id":"103","name":"vocal","type":2},{"id":"104","name":"fil","type":11},{"id":"105","name":"cat","type":4}]`
	placeOtherJSON    = `[{"id":"109","name":"general","type":0},{"id":"108","name":"salon-prive","type":0}]`
	placeBothRole     = "3072"
)

func placeRoutes(guilds string) routeTable {
	routes := deskRoutes(guilds)
	routes["GET /guilds/g1/roles"] = `[{"id":"g1","name":"everyone","permissions":"0"},{"id":"r1","name":"ops","permissions":"` + placeBothRole + `"}]`
	routes["GET /guilds/g1/channels"] = placeChannelsJSON
	routes["GET /guilds/g2/channels"] = placeOtherJSON
	routes["GET /guilds/g2/members/app1"] = `{"user":{"id":"app1"},"nick":"Bobby","roles":["r2"]}`
	routes["GET /guilds/g2/roles"] = `[{"id":"g2","name":"everyone","permissions":"0"},{"id":"r2","name":"ops","permissions":"` + placeBothRole + `"}]`
	return routes
}

func findPlace(t *testing.T, table routeTable, text string) (string, error) {
	t.Helper()
	var calls []string
	g := newRoutedDesk(t, table, deskVoice(), &calls)
	return g.FindBotPlace(context.Background(), deskAgent, text)
}

func TestFindBotPlaceResolvesAName(t *testing.T) {
	cases := map[string]string{
		"#general":     "101",
		"general":      "101",
		"  #general  ": "101",
		"GENERAL":      "101",
		"#Annonces":    "102",
		"annonces":     "102",
		"101":          "101",
		"<#101>":       "101",
		"<#102>":       "102",
	}
	for text, want := range cases {
		t.Run(text, func(t *testing.T) {
			id, err := findPlace(t, placeRoutes(oneGuild()), text)
			if err != nil || id != want {
				t.Fatalf("FindBotPlace(%q) = %q, %v; want %q", text, id, err, want)
			}
		})
	}
}

func TestFindBotPlaceRefusesWhatIsNotATextOrAnnouncementPlace(t *testing.T) {
	cases := []string{"#inconnu", "#vocal", "#fil", "#cat", "<#103>", "", "   "}
	for _, text := range cases {
		t.Run(text, func(t *testing.T) {
			_, err := findPlace(t, placeRoutes(oneGuild()), text)
			if !errors.Is(err, gateway.ErrUnknownBotPlace) {
				t.Fatalf("FindBotPlace(%q) error = %v, want ErrUnknownBotPlace", text, err)
			}
		})
	}
}

func TestFindBotPlaceNeedsViewAndSendOnTheServer(t *testing.T) {
	cases := map[string]struct {
		perm string
		want error
	}{
		"view and send": {"3072", nil},
		"administrator": {"8", nil},
		"view only":     {"1024", gateway.ErrUnknownBotPlace},
		"send only":     {"2048", gateway.ErrUnknownBotPlace},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			routes := placeRoutes(oneGuild())
			routes["GET /guilds/g1/roles"] = `[{"id":"g1","name":"everyone","permissions":"0"},{"id":"r1","name":"ops","permissions":"` + tc.perm + `"}]`
			id, err := findPlace(t, routes, "#general")
			if !errors.Is(err, tc.want) {
				t.Fatalf("FindBotPlace error = %v, want %v", err, tc.want)
			}
			if tc.want == nil && id != "101" {
				t.Fatalf("FindBotPlace = %q, want 101", id)
			}
		})
	}
}

func TestFindBotPlaceSharedNameIsAmbiguousUntilAnIdentifierIsGiven(t *testing.T) {
	routes := placeRoutes(twoGuilds())
	_, err := findPlace(t, routes, "#general")
	if !errors.Is(err, gateway.ErrAmbiguousBotPlace) {
		t.Fatalf("FindBotPlace error = %v, want ErrAmbiguousBotPlace", err)
	}
	id, err := findPlace(t, routes, "109")
	if err != nil || id != "109" {
		t.Fatalf("FindBotPlace(109) = %q, %v; want 109", id, err)
	}
}

func TestFindBotPlaceAnUnreadableServerBesideAMatchIsAnError(t *testing.T) {
	routes := placeRoutes(twoGuilds())
	delete(routes, "GET /guilds/g2/channels")
	_, err := findPlace(t, routes, "#general")
	if err == nil || errors.Is(err, gateway.ErrUnknownBotPlace) || errors.Is(err, gateway.ErrAmbiguousBotPlace) {
		t.Fatalf("FindBotPlace error = %v, want a read failure, not a verdict on the name", err)
	}
}

func TestFindBotPlaceAFailingPermissionReadIsAnError(t *testing.T) {
	routes := placeRoutes(oneGuild())
	delete(routes, "GET /guilds/g1/members/app1")
	_, err := findPlace(t, routes, "#general")
	if err == nil || errors.Is(err, gateway.ErrUnknownBotPlace) {
		t.Fatalf("FindBotPlace error = %v, want a read failure, not unknown", err)
	}
}

func TestFindBotPlaceAFailingServerListIsAnError(t *testing.T) {
	routes := placeRoutes(oneGuild())
	delete(routes, "GET /users/@me/guilds")
	_, err := findPlace(t, routes, "#general")
	if err == nil || errors.Is(err, gateway.ErrUnknownBotPlace) {
		t.Fatalf("FindBotPlace error = %v, want a read failure, not unknown", err)
	}
}

func TestFindBotPlaceOnlyReadsTheServersTheBotIsIn(t *testing.T) {
	var calls []string
	g := newRoutedDesk(t, placeRoutes(oneGuild()), deskVoice(), &calls)
	_, err := g.FindBotPlace(context.Background(), deskAgent, "#salon-prive")
	if !errors.Is(err, gateway.ErrUnknownBotPlace) {
		t.Fatalf("FindBotPlace error = %v, want ErrUnknownBotPlace", err)
	}
	if slices.ContainsFunc(calls, func(call string) bool { return strings.Contains(call, "/guilds/g2/") }) {
		t.Fatalf("calls = %v, want no read of a server the bot is not in", calls)
	}
}

func TestFindBotPlaceUsesOnlyTheOwnBotNeverTheHouseBot(t *testing.T) {
	var calls []string
	g := newRoutedDesk(t, placeRoutes(oneGuild()), deskVoice(), &calls)
	var houseCalls []string
	g.voices.house = botsWith(routedTransport(&houseCalls, placeRoutes(oneGuild())))("house")
	id, err := g.FindBotPlace(context.Background(), deskAgent, "#general")
	if err != nil || id != "101" {
		t.Fatalf("FindBotPlace = %q, %v; want 101", id, err)
	}
	if len(houseCalls) != 0 {
		t.Fatalf("house bot was read: %v", houseCalls)
	}
}

func TestFindBotPlaceWithoutOwnBotIsRefused(t *testing.T) {
	var calls []string
	g := newRoutedDesk(t, placeRoutes(oneGuild()), deskVoice(), &calls)
	_, err := g.FindBotPlace(context.Background(), "nobody", "#general")
	if !errors.Is(err, gateway.ErrNoOwnBot) {
		t.Fatalf("FindBotPlace error = %v, want ErrNoOwnBot", err)
	}
	if len(calls) != 0 {
		t.Fatalf("calls = %v, want none for an agent without a bot", calls)
	}
}
