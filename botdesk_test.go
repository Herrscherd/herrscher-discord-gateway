package discord

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
)

const testAppID = "app1"

func deskGateway(t *testing.T, transport http.RoundTripper) *Gateway {
	t.Helper()
	bots := newVoiceBots(nil)
	bots.register("bob", botsWith(transport)("tok"), testAppID)
	return &Gateway{voices: bots, log: testLog(), msgs: testMessages(), deskWait: time.Second}
}

func statusTransport(status int, calls *int) roundTripFunc {
	return func(*http.Request) (*http.Response, error) {
		*calls++
		return &http.Response{StatusCode: status, Header: http.Header{"Content-Type": {"application/json"}}, Body: http.NoBody}, nil
	}
}

func TestBotStandingWithoutOwnBotIsRefused(t *testing.T) {
	g := deskGateway(t, statusTransport(http.StatusNotFound, new(int)))
	_, err := g.BotStanding(context.Background(), "nobody", i18n.English)
	if !errors.Is(err, contracts.ErrNoOwnBot) {
		t.Fatalf("BotStanding error = %v, want ErrNoOwnBot", err)
	}
}

func TestBotStandingFailingReadsMarkPartialWithoutError(t *testing.T) {
	g := deskGateway(t, statusTransport(http.StatusNotFound, new(int)))
	standing, err := g.BotStanding(context.Background(), "bob", i18n.English)
	if err != nil {
		t.Fatalf("BotStanding error = %v, want nil when reads fail", err)
	}
	if !standing.Partial {
		t.Fatal("Partial = false, want true after failed reads")
	}
	if standing.Application.ID != testAppID {
		t.Fatalf("Application.ID = %q, want %q", standing.Application.ID, testAppID)
	}
	if standing.Limits.Message != gatewayMaxLen || standing.Limits.About != maxAboutRunes || standing.Limits.Nickname != maxNicknameRunes {
		t.Fatalf("Limits = %+v, want the gateway, about and nickname caps", standing.Limits)
	}
}

func TestInviteURLCarriesAppIDAndPermissions(t *testing.T) {
	parsed, err := url.Parse(inviteURL("42"))
	if err != nil {
		t.Fatalf("inviteURL is not a URL: %v", err)
	}
	query := parsed.Query()
	if query.Get("client_id") != "42" || query.Get("scope") != inviteScope {
		t.Fatalf("query = %v, want client_id 42 and scope %q", query, inviteScope)
	}
	if want := strconv.Itoa(int(permView | permSend | permEmbed | permAttach)); query.Get("permissions") != want {
		t.Fatalf("permissions = %q, want %q", query.Get("permissions"), want)
	}
}

func TestFactCacheExpiresAfterTTL(t *testing.T) {
	now := time.Unix(0, 0)
	cache := factCache{now: func() time.Time { return now }}
	cache.put("bob", slowFacts{})
	now = now.Add(factsTTL)
	if _, ok := cache.get("bob"); !ok {
		t.Fatal("facts expired at the TTL, want them kept until it is exceeded")
	}
	now = now.Add(time.Second)
	if _, ok := cache.get("bob"); ok {
		t.Fatal("facts still cached after the TTL, want them expired")
	}
}

func TestForgetDropsCachedFacts(t *testing.T) {
	var cache factCache
	cache.put("bob", slowFacts{})
	cache.forget("bob")
	if _, ok := cache.get("bob"); ok {
		t.Fatal("facts still cached after forget")
	}
}

func TestProfileRefusalsHappenBeforeAnyCall(t *testing.T) {
	long := strings.Repeat("a", maxAboutRunes+1)
	bmp := contracts.Picture{Data: []byte("x"), Format: "bmp"}
	cases := map[string]contracts.BotProfileChange{
		"about too long":    {About: &long},
		"nickname too long": {Nickname: ptr(strings.Repeat("n", maxNicknameRunes+1))},
		"unknown format":    {Image: &bmp},
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			calls := 0
			g := deskGateway(t, statusTransport(http.StatusOK, &calls))
			err := g.WriteBotProfile(context.Background(), "bob", change)
			if !errors.Is(err, contracts.ErrBotProfileRefused) {
				t.Fatalf("WriteBotProfile error = %v, want ErrBotProfileRefused", err)
			}
			if calls != 0 {
				t.Fatalf("%d platform calls, want none", calls)
			}
		})
	}
}

func TestProfileBadRequestIsWrittenOnce(t *testing.T) {
	calls := 0
	g := deskGateway(t, statusTransport(http.StatusBadRequest, &calls))
	err := g.WriteBotProfile(context.Background(), "bob", contracts.BotProfileChange{About: ptr("hello")})
	if !errors.Is(err, contracts.ErrBotProfileRefused) {
		t.Fatalf("WriteBotProfile error = %v, want ErrBotProfileRefused", err)
	}
	if calls != 1 {
		t.Fatalf("%d platform calls after a 400, want exactly 1", calls)
	}
}

func TestRefreshBotWithoutVoiceIsAnError(t *testing.T) {
	g := deskGateway(t, statusTransport(http.StatusOK, new(int)))
	if err := g.RefreshBot(context.Background(), "bob"); !errors.Is(err, errUnknownAgent) {
		t.Fatalf("RefreshBot error = %v, want errUnknownAgent", err)
	}
}

func TestSetPresenceWithoutConnectionKeepsTheFrameForIdentify(t *testing.T) {
	socket := newWS("wss://example.invalid", "tok", testLog(), nil, nil, nil)
	frame := presenceFrame{Status: presenceDND, Activities: []presenceActivity{{Name: "tests", Type: activityWatch}}}
	if err := socket.setPresence(context.Background(), frame); err != nil {
		t.Fatalf("setPresence error = %v", err)
	}
	if got := socket.currentPresence(); got.Status != presenceDND || len(got.Activities) != 1 {
		t.Fatalf("stored presence = %+v, want the dnd frame", got)
	}
}

func TestPausedVoiceIsInvisibleAndNeverRoutes(t *testing.T) {
	voice := contracts.AgentVoice{Agent: "bob", Reply: contracts.ReplyOnMention, Paused: true}
	var seen presenceWarnings
	if frame := presenceFor(voice, &seen, testLog()); frame.Status != presenceInvisible {
		t.Fatalf("paused status = %q, want invisible", frame.Status)
	}
	routes := buildRoutes([]contracts.AgentVoice{voice}, newVoiceBots(nil))
	if len(routes) != 1 || routes[0].reply != contracts.ReplyNever {
		t.Fatalf("routes = %+v, want one route that never replies", routes)
	}
}

func TestUnknownStatusFallsBackToDefault(t *testing.T) {
	var seen presenceWarnings
	if got := statusOf("sleeping", &seen, testLog()); got != defaultPresence {
		t.Fatalf("statusOf = %q, want %q", got, defaultPresence)
	}
	if seen.first("status:sleeping") {
		t.Fatal("unknown status was not recorded as warned")
	}
}

func TestSameVoicesSeesPauseIgnoresAndPresence(t *testing.T) {
	base := []contracts.AgentVoice{{Agent: "bob", Reply: contracts.ReplyOnMention}}
	changes := map[string]func(*contracts.AgentVoice){
		"paused":   func(v *contracts.AgentVoice) { v.Paused = true },
		"ignores":  func(v *contracts.AgentVoice) { v.Ignores.Private = true },
		"presence": func(v *contracts.AgentVoice) { v.Presence.Status = presenceIdle },
	}
	for name, change := range changes {
		t.Run(name, func(t *testing.T) {
			changed := cloneVoices(base)
			change(&changed[0])
			if sameVoices(base, changed) {
				t.Fatalf("sameVoices ignores a change of %s", name)
			}
		})
	}
}

func TestIgnoredMentionsAreDroppedUnlessAnsweringInChannel(t *testing.T) {
	const numericAppID = "123"
	msg := guildPing("u1", "<@"+numericAppID+"> hello", true)
	route := voiceRoute{reply: contracts.ReplyOnMention, appID: numericAppID, ignore: contracts.BotTriggers{Mentions: true}}
	if !route.ignores(msg, "") {
		t.Fatal("a mention is not ignored although Mentions is set")
	}
	inChannel := voiceRoute{reply: contracts.ReplyInChannels, channels: channelSet([]string{msg.ChannelID}), appID: numericAppID, ignore: contracts.BotTriggers{Mentions: true}}
	if inChannel.ignores(msg, "") {
		t.Fatal("a message in an answering channel is ignored")
	}
}

func TestStaySilentPostsNothingAndReportsHandled(t *testing.T) {
	r, ctrl := newVoiceRouter(t, nil, newVoiceBots(nil))
	ctrl.sendErr = contracts.ErrStaySilent
	if !r.sendToBound(context.Background(), ctrl, "s", "c1", guildPing("u1", "hi", false), false) {
		t.Fatal("sendToBound reports the message unhandled, want handled")
	}
	client, ok := r.c.(*fakeClient)
	if !ok {
		t.Fatalf("client = %T, want the fake one", r.c)
	}
	if len(client.sent) != 0 {
		t.Fatalf("posted %d messages on ErrStaySilent, want none", len(client.sent))
	}
}

func TestBotLinkReconnectionAndLatency(t *testing.T) {
	now := time.Unix(100, 0)
	link := newBotLink()
	link.now = func() time.Time { return now }
	link.ready()
	link.down()
	now = now.Add(3 * time.Second)
	link.ready()
	link.beat()
	now = now.Add(40 * time.Millisecond)
	link.acked()
	state := link.state()
	if len(state.Events) != 2 || state.Events[1].kind != linkReconnected || state.Events[1].after != 3*time.Second {
		t.Fatalf("events = %+v, want connected then reconnected after 3s", state.Events)
	}
	if state.Latency != 40*time.Millisecond {
		t.Fatalf("latency = %v, want 40ms", state.Latency)
	}
	if state.ConnectedAt.IsZero() {
		t.Fatal("ConnectedAt is zero after READY")
	}
}

func ptr[T any](value T) *T {
	return &value
}
