package discord

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/dctl"
	"github.com/coder/websocket"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher-contracts/i18n"
)

const (
	deskAgent          = "bob"
	deskGuild          = "g1"
	deskOtherGuild     = "g2"
	deskChannel        = "c1"
	deskUser           = testAppID
	deskOwner          = "u9"
	flagMessageContent = 1 << 18
	jsonContentType    = "application/json"
	textEveryMessage   = "Every message"
	textWhenMentioned  = "When mentioned"
	testWait           = 5 * time.Second
)

type routeTable map[string]string

func routedTransport(calls *[]string, table routeTable) roundTripFunc {
	return func(req *http.Request) (*http.Response, error) {
		call := req.Method + " " + req.URL.Path
		*calls = append(*calls, call)
		status, body := http.StatusNotFound, "{}"
		for route, reply := range table {
			method, path, _ := strings.Cut(route, " ")
			if req.Method == method && strings.HasSuffix(req.URL.Path, path) {
				status, body = http.StatusOK, reply
				break
			}
		}
		return &http.Response{
			StatusCode: status,
			Header:     http.Header{"Content-Type": {jsonContentType}},
			Body:       io.NopCloser(strings.NewReader(body)),
			Request:    req,
		}, nil
	}
}

func writesIn(calls []string) int {
	writes := 0
	for _, call := range calls {
		if !strings.HasPrefix(call, http.MethodGet+" ") {
			writes++
		}
	}
	return writes
}

func deskRoutes(guilds string) routeTable {
	return routeTable{
		"GET /users/@me":                            `{"id":"` + deskUser + `","username":"bob","banner":""}`,
		"GET /applications/@me":                     `{"id":"` + testAppID + `","description":"Helps.","flags":` + strconv.Itoa(flagMessageContent) + `}`,
		"GET /users/@me/guilds":                     guilds,
		"GET /applications/app1/commands":           `[{"name":"ask","description":"Ask"}]`,
		"GET /applications/app1/guilds/g1/commands": `[{"name":"guild","description":"Guild"}]`,
		"GET /guilds/g1/members/app1":               `{"user":{"id":"app1"},"nick":"Bobby","roles":["r1"]}`,
		"GET /guilds/g1/roles":                      `[{"id":"g1","name":"everyone","permissions":"0"},{"id":"r1","name":"ops","permissions":"1024"}]`,
		"GET /guilds/g2/roles":                      `[{"id":"g2","name":"everyone","permissions":"0"},{"id":"r2","name":"ops","permissions":"0"}]`,
		"GET /channels/c1":                          `{"id":"c1","name":"general","type":0,"guild_id":"g1"}`,
	}
}

func oneGuild() string {
	return `[{"id":"` + deskGuild + `","name":"Salon"}]`
}

func twoGuilds() string {
	return `[{"id":"` + deskGuild + `","name":"Salon"},{"id":"` + deskOtherGuild + `","name":"Autre"}]`
}

func deskVoice() gateway.AgentVoice {
	return gateway.AgentVoice{
		Agent:    deskAgent,
		Reply:    gateway.ReplyOnMention,
		Channels: []string{deskChannel},
		Presence: gateway.BotPresence{Status: presenceIdle, Activity: activityWatching, Text: "tests"},
	}
}

func newRoutedDesk(t *testing.T, table routeTable, voice gateway.AgentVoice, calls *[]string) *Gateway {
	t.Helper()
	transport := routedTransport(calls, table)
	client := botsWith(transport)("tok")
	global := dctl.New("tok", "", dctl.WithGlobalCommands(), dctl.WithHTTPClient(&http.Client{Transport: transport}))
	bots := newVoiceBots(nil)
	bots.register(bots.slot(deskAgent), client, testAppID)
	bots.registerGlobal(bots.slot(deskAgent), global)
	rt, _ := newVoiceRouter(t, []gateway.AgentVoice{voice}, bots)
	ctrl := directoryCtrl{fakeCtrl: newFakeCtrl(), voices: []gateway.AgentVoice{voice}}
	return &Gateway{voices: bots, log: testLog(), msgs: testMessages(), deskWait: time.Second, slash: &slash{ctrl: ctrl, router: rt}}
}

func commandNames(items []gateway.BotCommand) []string {
	names := make([]string, 0, len(items))
	for _, item := range items {
		names = append(names, item.Name)
	}
	return names
}

func readCompleteStanding(t *testing.T) gateway.BotStanding {
	t.Helper()
	var calls []string
	g := newRoutedDesk(t, deskRoutes(oneGuild()), deskVoice(), &calls)
	standing, err := g.BotStanding(context.Background(), deskAgent, i18n.English)
	if err != nil {
		t.Fatalf("BotStanding error = %v", err)
	}
	if standing.Partial {
		t.Fatalf("Partial = true, want a complete read; calls = %v", calls)
	}
	if writesIn(calls) != 0 {
		t.Fatalf("a read made writes: %v", calls)
	}
	return standing
}

func TestBotStandingReadsTheIdentityOfTheBot(t *testing.T) {
	standing := readCompleteStanding(t)
	if standing.Handle != "bob" || standing.Server != "Salon" {
		t.Fatalf("Handle, Server = %q, %q; want bob, Salon", standing.Handle, standing.Server)
	}
	if standing.Profile.Nickname != "Bobby" || standing.Profile.About != "Helps." {
		t.Fatalf("Profile = %+v, want nickname Bobby and the application description", standing.Profile)
	}
	if standing.Application.ID != testAppID || standing.Application.InviteURL != inviteURL(testAppID) {
		t.Fatalf("Application = %+v, want the bot application and its invite", standing.Application)
	}
}

func TestBotStandingReadsIntentsAndCommands(t *testing.T) {
	standing := readCompleteStanding(t)
	granted := make([]bool, 0, len(standing.Application.Intents))
	for _, intent := range standing.Application.Intents {
		granted = append(granted, intent.Granted)
	}
	if !slices.Equal(granted, []bool{true, false, false}) {
		t.Fatalf("intents granted = %v, want only message content", granted)
	}
	if !standing.Commands.Registered || !slices.Equal(commandNames(standing.Commands.Items), []string{"ask", "guild"}) {
		t.Fatalf("Commands = %+v, want the global and the server command", standing.Commands)
	}
}

func TestBotStandingListsThePresenceChoices(t *testing.T) {
	standing := readCompleteStanding(t)
	if got := statusValues(standing.Statuses); !slices.Equal(got, presenceStatuses()) {
		t.Fatalf("status values = %v, want %v", got, presenceStatuses())
	}
	wantTones := []contracts.Tone{contracts.ToneSuccess, contracts.ToneWarning, contracts.ToneDanger, contracts.ToneDefault}
	for index, status := range standing.Statuses {
		if status.Tone != wantTones[index] {
			t.Fatalf("tone of %s = %q, want %q", status.Value, status.Tone, wantTones[index])
		}
	}
	if got := optionValues(standing.Activities); !slices.Equal(got, deskActivities()) {
		t.Fatalf("activity values = %v, want %v", got, deskActivities())
	}
}

func TestBotStandingReadsPermissionsAndPlaces(t *testing.T) {
	standing := readCompleteStanding(t)
	if !standing.Permissions[0].Granted || standing.Permissions[1].Granted || standing.Permissions[2].Granted || standing.Permissions[3].Granted {
		t.Fatalf("Permissions = %+v, want only view granted through the ops role", standing.Permissions)
	}
	if len(standing.Places) != 2 || standing.Places[0].Trigger != textEveryMessage || standing.Places[1].Name != "#general" {
		t.Fatalf("Places = %+v, want the direct messages then #general", standing.Places)
	}
	if !standing.Places[0].Answers || standing.Places[1].Answers || standing.Places[1].Trigger != textWhenMentioned {
		t.Fatalf("Places answers = %v, %v; want direct answering, channel not", standing.Places[0].Answers, standing.Places[1].Answers)
	}
}

func TestBotStandingNamesTheGroupsAMessageCarries(t *testing.T) {
	standing := readCompleteStanding(t)
	want := []gateway.BotGroup{{ID: roleGroups(deskGuild, []string{"r1"})[0], Name: "@ops"}}
	if !slices.Equal(standing.Groups, want) {
		t.Fatalf("Groups = %+v, want %+v, without the role everyone holds", standing.Groups, want)
	}
}

func TestBotStandingTellsApartTheGroupsOfTwoServers(t *testing.T) {
	var calls []string
	g := newRoutedDesk(t, deskRoutes(twoGuilds()), deskVoice(), &calls)
	standing, err := g.BotStanding(context.Background(), deskAgent, i18n.English)
	if err != nil {
		t.Fatalf("BotStanding error = %v", err)
	}
	want := []gateway.BotGroup{
		{ID: roleGroups(deskGuild, []string{"r1"})[0], Name: "@ops (Salon)"},
		{ID: roleGroups(deskOtherGuild, []string{"r2"})[0], Name: "@ops (Autre)"},
	}
	if !slices.Equal(standing.Groups, want) {
		t.Fatalf("Groups = %+v, want %+v", standing.Groups, want)
	}
}

func statusValues(statuses []gateway.BotStatus) []string {
	values := make([]string, 0, len(statuses))
	for _, status := range statuses {
		values = append(values, status.Value)
	}
	return values
}

func optionValues(options []gateway.BotOption) []string {
	values := make([]string, 0, len(options))
	for _, option := range options {
		values = append(values, option.Value)
	}
	return values
}

func TestBotStandingKeepsPlacesAndGlobalCommandsWithTwoServers(t *testing.T) {
	var calls []string
	g := newRoutedDesk(t, deskRoutes(twoGuilds()), deskVoice(), &calls)
	standing, err := g.BotStanding(context.Background(), deskAgent, i18n.English)
	if err != nil {
		t.Fatalf("BotStanding error = %v", err)
	}
	if standing.Partial {
		t.Fatalf("Partial = true with two servers, want no partial read; calls = %v", calls)
	}
	if standing.Server != "" || standing.Profile.Nickname != "" {
		t.Fatalf("Server, Nickname = %q, %q; want empty with two servers", standing.Server, standing.Profile.Nickname)
	}
	if len(standing.Places) != 2 {
		t.Fatalf("Places = %+v, want the direct messages and the channel", standing.Places)
	}
	if !slices.Equal(commandNames(standing.Commands.Items), []string{"ask"}) {
		t.Fatalf("Commands = %+v, want only the global command", standing.Commands.Items)
	}
}

func TestAnIncompleteReadIsReadAgain(t *testing.T) {
	const applicationRoute = "GET /applications/@me"
	var calls []string
	routes := deskRoutes(oneGuild())
	application := routes[applicationRoute]
	delete(routes, applicationRoute)
	g := newRoutedDesk(t, routes, deskVoice(), &calls)
	first, err := g.BotStanding(context.Background(), deskAgent, i18n.English)
	if err != nil {
		t.Fatalf("BotStanding error = %v", err)
	}
	if !first.Partial || first.Profile.About != "" {
		t.Fatalf("Partial, About = %v, %q; want a partial read without the description", first.Partial, first.Profile.About)
	}
	routes[applicationRoute] = application
	second, err := g.BotStanding(context.Background(), deskAgent, i18n.English)
	if err != nil {
		t.Fatalf("BotStanding error = %v", err)
	}
	if second.Partial || second.Profile.About != "Helps." {
		t.Fatalf("Partial, About = %v, %q; want the description once Discord answers", second.Partial, second.Profile.About)
	}
}

func TestAPausedBotAnswersInNoPlace(t *testing.T) {
	var calls []string
	voice := deskVoice()
	voice.Paused = true
	g := newRoutedDesk(t, deskRoutes(oneGuild()), voice, &calls)
	standing, err := g.BotStanding(context.Background(), deskAgent, i18n.English)
	if err != nil {
		t.Fatalf("BotStanding error = %v", err)
	}
	if len(standing.Places) != 2 || standing.Places[0].Answers || standing.Places[1].Answers {
		t.Fatalf("Places = %+v, want two places without any answer", standing.Places)
	}
}

func TestPlacesLeaveWhoEmptyWhenEveryoneIsAllowed(t *testing.T) {
	var calls []string
	g := newRoutedDesk(t, deskRoutes(oneGuild()), deskVoice(), &calls)
	g.slash.router.acl = &accessPolicy{allowAll: true}
	standing, err := g.BotStanding(context.Background(), deskAgent, i18n.English)
	if err != nil {
		t.Fatalf("BotStanding error = %v", err)
	}
	for _, place := range standing.Places {
		if place.Who != "" {
			t.Fatalf("Who = %q for %q, want empty when everyone is allowed", place.Who, place.Name)
		}
	}
}

func pngPicture(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewGray(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

func TestNicknameWithTwoServersIsRefusedBeforeAnyWrite(t *testing.T) {
	var calls []string
	g := newRoutedDesk(t, deskRoutes(twoGuilds()), deskVoice(), &calls)
	change := gateway.BotProfileChange{About: ptr("new about"), Nickname: ptr("Bo")}
	err := g.WriteBotProfile(context.Background(), deskAgent, change)
	if !errors.Is(err, gateway.ErrBotProfileRefused) {
		t.Fatalf("WriteBotProfile error = %v, want ErrBotProfileRefused", err)
	}
	if writesIn(calls) != 0 {
		t.Fatalf("%d writes after a refused nickname, want none: %v", writesIn(calls), calls)
	}
}

func TestImageWithAnotherRealFormatIsRefusedBeforeAnyWrite(t *testing.T) {
	var calls []string
	g := newRoutedDesk(t, deskRoutes(oneGuild()), deskVoice(), &calls)
	change := gateway.BotProfileChange{About: ptr("new about"), Image: &gateway.Picture{Data: pngPicture(t), Format: pictureJPEG}}
	err := g.WriteBotProfile(context.Background(), deskAgent, change)
	if !errors.Is(err, gateway.ErrBotProfileRefused) {
		t.Fatalf("WriteBotProfile error = %v, want ErrBotProfileRefused", err)
	}
	if writesIn(calls) != 0 {
		t.Fatalf("%d writes after a refused picture, want none: %v", writesIn(calls), calls)
	}
}

func TestUnsupportedImageTypeFromTheClientIsARefusal(t *testing.T) {
	err := profileWriteError("banner", &dctl.UnsupportedImageError{Type: "image/bmp"})
	if !errors.Is(err, gateway.ErrBotProfileRefused) {
		t.Fatalf("profileWriteError = %v, want ErrBotProfileRefused", err)
	}
}

func pingReply() messageCreate {
	return messageCreate{
		ID:         "m1",
		ChannelID:  deskChannel,
		GuildID:    deskGuild,
		Content:    "hello",
		Author:     dctl.Author{ID: "u1"},
		Mentions:   []dctl.Author{{ID: testAppID}},
		Referenced: &dctl.Message{Author: dctl.Author{ID: testAppID}},
	}
}

func TestPingReplyStaysWhenOnlyMentionsAreIgnored(t *testing.T) {
	route := voiceRoute{reply: gateway.ReplyOnMention, appID: testAppID, ignore: gateway.BotTriggers{Mentions: true}}
	if route.ignores(pingReply(), "") {
		t.Fatal("a reply with an implicit mention is dropped, want it kept when only Mentions is ignored")
	}
}

func TestPingReplyIsDroppedWhenRepliesAreIgnored(t *testing.T) {
	route := voiceRoute{reply: gateway.ReplyOnMention, appID: testAppID, ignore: gateway.BotTriggers{Replies: true}}
	if !route.ignores(pingReply(), "") {
		t.Fatal("a reply is kept although Replies is ignored")
	}
}

func TestReplyWithExplicitMentionDropsOnlyWhenEveryTriggerIsIgnored(t *testing.T) {
	const numericAppID = "123"
	msg := pingReply()
	msg.Content = "<@" + numericAppID + "> hello"
	msg.Referenced.Author.ID = numericAppID
	onlyMentions := voiceRoute{reply: gateway.ReplyOnMention, appID: numericAppID, ignore: gateway.BotTriggers{Mentions: true}}
	if onlyMentions.ignores(msg, "") {
		t.Fatal("a mention and a reply are dropped although the reply is still answered")
	}
	both := voiceRoute{reply: gateway.ReplyOnMention, appID: numericAppID, ignore: gateway.BotTriggers{Mentions: true, Replies: true}}
	if !both.ignores(msg, "") {
		t.Fatal("a mention and a reply are kept although both are ignored")
	}
}

func TestDirectMessageIsDroppedWhenPrivateIsIgnored(t *testing.T) {
	msg := messageCreate{ID: "m2", ChannelID: "dm1", Content: "hi", Author: dctl.Author{ID: "u1"}}
	ignoring := voiceRoute{reply: gateway.ReplyOnMention, appID: testAppID, ignore: gateway.BotTriggers{Private: true}}
	if !ignoring.ignores(msg, "") {
		t.Fatal("a direct message is kept although Private is ignored")
	}
	open := voiceRoute{reply: gateway.ReplyOnMention, appID: testAppID}
	if open.ignores(msg, "") {
		t.Fatal("a direct message is dropped without any ignore rule")
	}
}

func TestWhoIsEmptyOnlyWhenEveryoneIsAllowed(t *testing.T) {
	cases := map[string]struct {
		access *accessPolicy
		open   bool
	}{
		"allow all":      {&accessPolicy{allowAll: true}, true},
		"wildcard users": {&accessPolicy{users: idSet{"*": true}}, true},
		"channels only":  {&accessPolicy{channels: channelSet([]string{deskChannel})}, true},
		"owner only":     {&accessPolicy{owner: deskOwner}, false},
		"listed users":   {&accessPolicy{users: idSet{deskOwner: true}}, false},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			g := &Gateway{msgs: testMessages(), slash: &slash{router: &router{acl: tc.access}}}
			who := (&standingRead{g: g, lang: i18n.English}).who()
			if (who == "") != tc.open {
				t.Fatalf("who = %q, want empty=%v", who, tc.open)
			}
		})
	}
}

func TestSetPresenceWritesTheFrameOnAnOpenConnection(t *testing.T) {
	received := make(chan presenceUpdate, 1)
	url := fakeGateway(t, func(ctx context.Context, conn *websocket.Conn) {
		_, data, err := conn.Read(ctx)
		if err != nil {
			return
		}
		var update presenceUpdate
		if json.Unmarshal(data, &update) == nil {
			received <- update
		}
	})
	ctx, cancel := context.WithTimeout(context.Background(), testWait)
	defer cancel()
	socket := newWS(url, "tok", testLog(), nil, nil, nil)
	conn, err := socket.dial(ctx)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.CloseNow()
	socket.track(conn)
	frame := presenceFrame{Status: presenceDND, Activities: []presenceActivity{{Name: "tests", Type: activityWatch}}}
	if err := socket.setPresence(ctx, frame); err != nil {
		t.Fatalf("setPresence error = %v", err)
	}
	select {
	case update := <-received:
		if update.Op != opPresenceUpdate || update.D.Status != presenceDND {
			t.Fatalf("gateway received %+v, want a presence update with dnd", update)
		}
	case <-ctx.Done():
		t.Fatal("no presence update reached the gateway")
	}
}

func TestSetPresenceOnAClosedConnectionKeepsTheFrameWithoutError(t *testing.T) {
	url := fakeGateway(t, func(ctx context.Context, conn *websocket.Conn) {
		if _, _, err := conn.Read(ctx); err != nil {
			return
		}
	})
	ctx, cancel := context.WithTimeout(context.Background(), testWait)
	defer cancel()
	socket := newWS(url, "tok", testLog(), nil, nil, nil)
	conn, err := socket.dial(ctx)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	socket.track(conn)
	conn.CloseNow()
	frame := presenceFrame{Status: presenceIdle, Activities: []presenceActivity{}}
	if err := socket.setPresence(ctx, frame); err != nil {
		t.Fatalf("setPresence error = %v, want nil: the frame applies at the next identify", err)
	}
	if got := socket.currentPresence(); got.Status != presenceIdle {
		t.Fatalf("stored presence = %+v, want the idle frame", got)
	}
}
