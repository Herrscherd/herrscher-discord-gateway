package discord

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
)

type fakeDMOpener struct {
	opened []string
	err    error
}

func (f *fakeDMOpener) OpenDM(_ context.Context, userID string) (string, error) {
	f.opened = append(f.opened, userID)
	if f.err != nil {
		return "", f.err
	}
	return "dm-" + userID, nil
}

func dmGateway(f *fakeClient, opener dmOpener) *Gateway {
	g := NewGateway(f, testRun(), testMessages(), testLog())
	g.dms = opener
	return g
}

func withPrincipal(principal string) context.Context {
	return contracts.WithPrincipal(context.Background(), principal)
}

func dmInput(user, text string) command.Input {
	return command.Input{Args: map[string]string{"user": user, "text": text}}
}

func withOpener(t *testing.T, g *Gateway, userID string) {
	t.Helper()
	store := newBindStore(filepath.Join(t.TempDir(), "binds.json"), testLog())
	if err := store.SetOpener("s1", "inc1", userID); err != nil {
		t.Fatalf("SetOpener: %v", err)
	}
	g.slash = &slash{binds: store, ctrl: &fakeCtrl{sessions: []contracts.SessionInfo{{Name: "s1", Incarnation: "inc1"}}}}
	g.sinks = newSinks(testWiring(&fakeRender{}), staticLevels(defaultLevel))
	g.sinks.rooms.nameOf = g.sessionNameOf
}

func withSessions(g *Gateway, f *fakeRender, sessions ...contracts.SessionInfo) {
	if g.slash == nil {
		g.slash = &slash{}
	}
	g.slash.ctrl = &fakeCtrl{sessions: sessions}
	g.sinks = newSinks(testWiring(f), staticLevels(defaultLevel))
	g.sinks.rooms.nameOf = g.sessionNameOf
}

func requireRefused(t *testing.T, err error) {
	t.Helper()
	if !errors.Is(err, contracts.ErrAccessRefused) {
		t.Fatalf("err = %v, want an access refusal", err)
	}
	if code := contracts.NoticeOf(err).Code; code != contracts.CodeAccessRefused {
		t.Fatalf("notice code = %v, want CodeAccessRefused", code)
	}
}

func TestUserDMOpensTheChannelAndPosts(t *testing.T) {
	f := &fakeClient{}
	opener := &fakeDMOpener{}
	g := dmGateway(f, opener)

	res, err := g.dmUser(withPrincipal(operatorPrincipal), dmInput("u9", "bonjour"))
	if err != nil {
		t.Fatalf("dmUser: %v", err)
	}
	if len(opener.opened) != 1 || opener.opened[0] != "u9" {
		t.Fatalf("opened = %v, want one channel for u9", opener.opened)
	}
	if len(f.sent) != 1 || f.sent[0] != (outMsg{"dm-u9", "bonjour"}) {
		t.Fatalf("sent = %+v, want bonjour in dm-u9", f.sent)
	}
	if res.Data() == nil {
		t.Fatal("dmUser returned no data result")
	}
}

func TestUserDMSplitsLongTextLikeChannelPost(t *testing.T) {
	f := &fakeClient{}
	g := dmGateway(f, &fakeDMOpener{})
	long := strings.Repeat("a", gatewayMaxLen*2+500)

	if _, err := g.dmUser(withPrincipal(operatorPrincipal), dmInput("u9", long)); err != nil {
		t.Fatalf("dmUser: %v", err)
	}
	if len(f.sent) != 3 {
		t.Fatalf("sent %d parts, want 3", len(f.sent))
	}
	for _, part := range f.sent {
		if part.channel != "dm-u9" {
			t.Fatalf("part sent to %q, want dm-u9", part.channel)
		}
		if n := len([]rune(part.content)); n > gatewayMaxLen {
			t.Fatalf("part of %d runes exceeds %d", n, gatewayMaxLen)
		}
	}
}

func TestUserDMRefusesAnUnauthorisedRecipientWithoutName(t *testing.T) {
	f := &fakeClient{}
	opener := &fakeDMOpener{}
	g := dmGateway(f, opener)
	withOpener(t, g, "opener1")

	_, err := g.dmUser(withPrincipal("session:s1"), dmInput("stranger42", "salut"))
	requireRefused(t, err)
	if strings.Contains(err.Error(), "stranger42") {
		t.Fatalf("refusal names the recipient: %v", err)
	}
	if len(opener.opened) != 0 || len(f.sent) != 0 {
		t.Fatalf("a refused DM opened %v and sent %+v", opener.opened, f.sent)
	}
}

func TestUserDMRefusesWithoutAnyPrincipal(t *testing.T) {
	f := &fakeClient{}
	opener := &fakeDMOpener{}
	g := dmGateway(f, opener)

	_, err := g.dmUser(context.Background(), dmInput("u9", "salut"))
	requireRefused(t, err)
	if len(opener.opened) != 0 || len(f.sent) != 0 {
		t.Fatalf("an unidentified caller opened %v and sent %+v", opener.opened, f.sent)
	}
}

func TestUserDMRefusesAGatewayUserPrincipal(t *testing.T) {
	g := dmGateway(&fakeClient{}, &fakeDMOpener{})
	withOpener(t, g, "u9")

	_, err := g.dmUser(withPrincipal(principalPrefix+"u9"), dmInput("u9", "salut"))
	requireRefused(t, err)
}

func TestUserDMAllowsTheOpenerOfTheSession(t *testing.T) {
	f := &fakeClient{}
	g := dmGateway(f, &fakeDMOpener{})
	withOpener(t, g, "opener1")

	if _, err := g.dmUser(withPrincipal("session:s1"), dmInput("opener1", "bonjour")); err != nil {
		t.Fatalf("dmUser to the opener: %v", err)
	}
	if len(f.sent) != 1 {
		t.Fatalf("sent = %+v, want the message to the opener", f.sent)
	}
}

func TestUserDMAllowsThePeopleWhoSpokeToTheSession(t *testing.T) {
	f := &fakeClient{}
	g := dmGateway(f, &fakeDMOpener{})
	withOpener(t, g, "opener1")
	g.slash.binds.NoteParticipant("s1", "c1", "speaker2")

	if _, err := g.dmUser(withPrincipal("session:s1"), dmInput("speaker2", "salut")); err != nil {
		t.Fatalf("dmUser to a person who spoke to the session: %v", err)
	}
	if len(f.sent) != 1 {
		t.Fatalf("sent = %+v, want the message to the participant", f.sent)
	}
}

func TestUserDMRefusesThePeopleOfAnotherSession(t *testing.T) {
	g := dmGateway(&fakeClient{}, &fakeDMOpener{})
	withOpener(t, g, "opener1")
	g.slash.binds.NoteParticipant("s2", "c1", "speaker2")

	_, err := g.dmUser(withPrincipal("session:s1"), dmInput("speaker2", "salut"))
	requireRefused(t, err)
	if strings.Contains(err.Error(), "speaker2") {
		t.Fatalf("refusal names the recipient: %v", err)
	}
}

func TestUserDMRefusesOperatorWithoutUserBeforeAnyCall(t *testing.T) {
	f := &fakeClient{}
	opener := &fakeDMOpener{}
	g := dmGateway(f, opener)

	_, err := g.dmUser(withPrincipal(operatorPrincipal), dmInput("", "salut"))
	if !errors.Is(err, errDMNoUser) {
		t.Fatalf("err = %v, want the missing user reported", err)
	}
	if len(opener.opened) != 0 || len(f.sent) != 0 {
		t.Fatalf("a call without user opened %v and sent %+v", opener.opened, f.sent)
	}
}

func rateLimitedServer(t *testing.T, retryAfter string, limited int32, requests *atomic.Int32) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if requests.Add(1) <= limited {
			w.Header().Set("Retry-After", retryAfter)
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if _, err := w.Write([]byte(`{"id":"dm-777"}`)); err != nil {
			t.Errorf("write the DM channel: %v", err)
		}
	}))
}

func TestOpenDMRetriesOnceWhenRetryAfterIsShort(t *testing.T) {
	var requests atomic.Int32
	server := rateLimitedServer(t, "0", 1, &requests)
	defer server.Close()

	id, err := newDMChannels("tok", server.URL, server.Client()).OpenDM(context.Background(), "u9")
	if err != nil || id != "dm-777" {
		t.Fatalf("OpenDM = %q, %v, want dm-777 after one retry", id, err)
	}
	if n := requests.Load(); n != 2 {
		t.Fatalf("requests = %d, want the call and one retry", n)
	}
}

func TestOpenDMFailsWhenRetryAfterIsLong(t *testing.T) {
	var requests atomic.Int32
	server := rateLimitedServer(t, "30", 1, &requests)
	defer server.Close()

	_, err := newDMChannels("tok", server.URL, server.Client()).OpenDM(context.Background(), "u9")
	if !errors.Is(err, errDMRateLimited) {
		t.Fatalf("err = %v, want the rate limit reported", err)
	}
	if n := requests.Load(); n != 1 {
		t.Fatalf("requests = %d, want no retry beyond the ceiling", n)
	}
}

func TestOpenDMRetriesOnlyOnce(t *testing.T) {
	var requests atomic.Int32
	server := rateLimitedServer(t, "0", 2, &requests)
	defer server.Close()

	_, err := newDMChannels("tok", server.URL, server.Client()).OpenDM(context.Background(), "u9")
	if !errors.Is(err, errDMRateLimited) {
		t.Fatalf("err = %v, want the rate limit after the single retry", err)
	}
	if n := requests.Load(); n != 2 {
		t.Fatalf("requests = %d, want exactly two", n)
	}
}

func TestUserDMRefusesWhenTheUserClosedDMsWithoutName(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	defer server.Close()
	f := &fakeClient{}
	g := dmGateway(f, newDMChannels("tok", server.URL, server.Client()))
	withOpener(t, g, "u9")

	_, err := g.dmUser(withPrincipal("session:s1"), dmInput("u9", "salut"))
	requireRefused(t, err)
	if strings.Contains(err.Error(), "u9") || strings.Contains(err.Error(), "403") {
		t.Fatalf("refusal leaks the recipient or the status: %v", err)
	}
	if len(f.sent) != 0 {
		t.Fatalf("sent = %+v, want nothing sent", f.sent)
	}
}

func dmChannelServer(t *testing.T, opens *atomic.Int32) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != dmChannelsPath {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("Authorization") != "Bot tok" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		var sent struct {
			RecipientID string `json:"recipient_id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&sent); err != nil || sent.RecipientID != "u9" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		opens.Add(1)
		w.Header().Set("Content-Type", "application/json")
		if _, err := w.Write([]byte(`{"id":"dm-777"}`)); err != nil {
			t.Errorf("write the DM channel: %v", err)
		}
	}))
}

func TestUserDMOpensAChannelOnceAndCachesIt(t *testing.T) {
	var opens atomic.Int32
	server := dmChannelServer(t, &opens)
	defer server.Close()

	opener := newDMChannels("tok", server.URL, server.Client())
	for range 2 {
		id, err := opener.OpenDM(context.Background(), "u9")
		if err != nil {
			t.Fatalf("OpenDM: %v", err)
		}
		if id != "dm-777" {
			t.Fatalf("channel = %q, want dm-777", id)
		}
	}
	if n := opens.Load(); n != 1 {
		t.Fatalf("the DM channel was opened %d times, want once", n)
	}
}

func TestUserDMReportsAFailedOpenWithoutLeakingTheToken(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	_, err := newDMChannels("tok", server.URL, server.Client()).OpenDM(context.Background(), "u9")
	if !errors.Is(err, errDMOpen) || !strings.Contains(err.Error(), "500") {
		t.Fatalf("err = %v, want the HTTP status", err)
	}
	if strings.Contains(err.Error(), "tok") {
		t.Fatalf("the error leaks the token: %v", err)
	}
}

func TestOpenerIsPersistedPerSession(t *testing.T) {
	store := newBindStore(filepath.Join(t.TempDir(), "binds.json"), testLog())
	if err := store.SetOpener("s1", "inc1", "u1"); err != nil {
		t.Fatalf("SetOpener: %v", err)
	}
	if got := store.Opener("s1", "inc1"); got != "u1" {
		t.Fatalf("Opener = %q, want u1", got)
	}
	if got := store.Opener("other", "inc1"); got != "" {
		t.Fatalf("Opener of an unknown session = %q, want empty", got)
	}
}

func TestOpenerOfARecreatedSessionIsNotAccepted(t *testing.T) {
	f := &fakeClient{}
	g := dmGateway(f, &fakeDMOpener{})
	withOpener(t, g, "opener1")
	g.slash.ctrl = &fakeCtrl{sessions: []contracts.SessionInfo{{Name: "s1", Incarnation: "inc2"}}}

	if got := g.slash.binds.Opener("s1", "inc2"); got != "" {
		t.Fatalf("Opener for the new incarnation = %q, want none", got)
	}
	_, err := g.dmUser(withPrincipal("session:s1"), dmInput("opener1", "salut"))
	requireRefused(t, err)
	if len(f.sent) != 0 {
		t.Fatalf("sent = %+v, want nothing sent to the old opener", f.sent)
	}
}

func TestOpenerWithoutAKnownIncarnationIsNotAccepted(t *testing.T) {
	store := newBindStore(filepath.Join(t.TempDir(), "binds.json"), testLog())
	if err := store.SetOpener("s1", "", "u1"); err != nil {
		t.Fatalf("SetOpener: %v", err)
	}
	if got := store.Opener("s1", ""); got != "" {
		t.Fatalf("Opener without incarnation = %q, want none", got)
	}
}

func capGateway(t *testing.T) (*Gateway, *fakeClient) {
	t.Helper()
	f := &fakeClient{}
	g := dmGateway(f, &fakeDMOpener{})
	withOpener(t, g, "opener1")
	for _, user := range []string{"u2", "u3", "u4", "u5"} {
		g.slash.binds.NoteParticipant("s1", "c1", user)
	}
	return g, f
}

func TestSessionDMReachesOneRecipientOncePerTurn(t *testing.T) {
	g, f := capGateway(t)
	ctx := withPrincipal("session:s1")

	if _, err := g.dmUser(ctx, dmInput("u2", "premier")); err != nil {
		t.Fatalf("first dmUser: %v", err)
	}
	_, err := g.dmUser(ctx, dmInput("u2", "second"))
	requireRefused(t, err)
	if !strings.Contains(err.Error(), g.msgs.say("discord.dm.recipient_limit", nil)) {
		t.Fatalf("err = %v, want the recipient limit text", err)
	}
	if len(f.sent) != 1 {
		t.Fatalf("sent = %+v, want only the first message", f.sent)
	}
}

func TestSessionDMIsCappedAtThreeMessagesPerTurn(t *testing.T) {
	g, f := capGateway(t)
	ctx := withPrincipal("session:s1")

	for _, user := range []string{"u2", "u3", "u4"} {
		if _, err := g.dmUser(ctx, dmInput(user, "bonjour")); err != nil {
			t.Fatalf("dmUser to %s: %v", user, err)
		}
	}
	_, err := g.dmUser(ctx, dmInput("u5", "au-delà"))
	requireRefused(t, err)
	if !strings.Contains(err.Error(), g.msgs.say("discord.dm.turn_limit", map[string]any{"Limit": dmTurnLimit})) {
		t.Fatalf("err = %v, want the turn limit text", err)
	}
	if len(f.sent) != 3 {
		t.Fatalf("sent %d messages, want exactly 3", len(f.sent))
	}
}

func TestSessionDMLimitsResetWithTheNextTurn(t *testing.T) {
	g, f := capGateway(t)
	ctx := withPrincipal("session:s1")
	for _, user := range []string{"u2", "u3", "u4"} {
		if _, err := g.dmUser(ctx, dmInput(user, "bonjour")); err != nil {
			t.Fatalf("dmUser to %s: %v", user, err)
		}
	}
	g.sinks.turns.startTurn("s1", "")

	for _, user := range []string{"u2", "u5"} {
		if _, err := g.dmUser(ctx, dmInput(user, "encore")); err != nil {
			t.Fatalf("dmUser to %s in the next turn: %v", user, err)
		}
	}
	if len(f.sent) != 5 {
		t.Fatalf("sent %d messages, want 5 across two turns", len(f.sent))
	}
}

func TestOperatorDMIsNotCapped(t *testing.T) {
	f := &fakeClient{}
	g := dmGateway(f, &fakeDMOpener{})
	ctx := withPrincipal(operatorPrincipal)

	for range 5 {
		if _, err := g.dmUser(ctx, dmInput("u9", "opérateur")); err != nil {
			t.Fatalf("operator dmUser: %v", err)
		}
	}
	if len(f.sent) != 5 {
		t.Fatalf("sent %d messages, want the operator uncapped", len(f.sent))
	}
}

func TestUserDMVerbDeclaresSendLevel(t *testing.T) {
	g := dmGateway(&fakeClient{}, &fakeDMOpener{})
	cmd := cmdNamed(t, g, "user", "dm")
	if cmd.Facts().Effect.Level() != contracts.LevelSend {
		t.Fatalf("user dm level = %v, want send", cmd.Facts().Effect.Level())
	}
}

func TestSessionDMReleasesItsReservationWhenTheSendFails(t *testing.T) {
	cases := []struct {
		name   string
		breakG func(g *Gateway, f *fakeClient)
		repair func(g *Gateway, f *fakeClient)
	}{
		{
			name:   "open fails",
			breakG: func(g *Gateway, _ *fakeClient) { g.dms = &fakeDMOpener{err: errDMOpen} },
			repair: func(g *Gateway, _ *fakeClient) { g.dms = &fakeDMOpener{} },
		},
		{
			name:   "post fails",
			breakG: func(_ *Gateway, f *fakeClient) { f.sendErr = errors.New("discord post") },
			repair: func(_ *Gateway, f *fakeClient) { f.sendErr = nil },
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			g, f := capGateway(t)
			ctx := withPrincipal("session:s1")
			tc.breakG(g, f)
			if _, err := g.dmUser(ctx, dmInput("u2", "premier")); err == nil {
				t.Fatal("dmUser succeeded, want the failure reported")
			}
			tc.repair(g, f)
			if _, err := g.dmUser(ctx, dmInput("u2", "second")); err != nil {
				t.Fatalf("second dmUser to the same recipient: %v, want the reservation released", err)
			}
		})
	}
}

func TestSessionDMKeepsItsReservationAfterAPartialSend(t *testing.T) {
	g, f := capGateway(t)
	ctx := withPrincipal("session:s1")
	f.sendErr = errors.New("discord post")
	f.sendErrAt = 2

	if _, err := g.dmUser(ctx, dmInput("u2", strings.Repeat("a", gatewayMaxLen+10))); err == nil {
		t.Fatal("dmUser succeeded, want the second part failure reported")
	}
	f.sendErr, f.sendErrAt = nil, 0

	_, err := g.dmUser(ctx, dmInput("u2", "second"))
	requireRefused(t, err)
	if !strings.Contains(err.Error(), g.msgs.say("discord.dm.recipient_limit", nil)) {
		t.Fatalf("err = %v, want the recipient limit, the partly sent DM still reserved", err)
	}
}
