package discord

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"testing"

	"github.com/Herrscherd/dctl"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher-contracts/i18n"
)

type fakeCtrl struct {
	repos       []gateway.RepoRef
	sessions    []contracts.SessionInfo
	created     []gateway.CreateSession
	submitted   map[string][]gateway.Inbound
	live        map[string]bool
	picked      map[string][]string
	interrupted []string
	closed      []closeCall
	principals  []string
	closeErr    error
	createErr   error
	sendErr     error
	sessionGone bool
	dispatched  contracts.Result
	dispatchErr error
}

type closeCall struct {
	name  string
	force bool
}

func newFakeCtrl() *fakeCtrl {
	return &fakeCtrl{
		submitted: make(map[string][]gateway.Inbound),
		live:      make(map[string]bool),
		picked:    make(map[string][]string),
	}
}

func (f *fakeCtrl) Dispatch(ctx context.Context, args []string) (contracts.Result, error) {
	if pick, isPick := pickOperands(args); isPick {
		f.principals = append(f.principals, contracts.PrincipalFrom(ctx))
		if !f.Pick(pick.session, pick.value) {
			return contracts.Result{}, errNoPendingPick
		}
	}
	return f.dispatched, f.dispatchErr
}

var errNoPendingPick = errors.New("no choice is pending in this session")

type dispatchedPick struct {
	session string
	value   string
}

func pickOperands(args []string) (dispatchedPick, bool) {
	if len(args) != 4 || args[0] != "session" || args[1] != "pick" {
		return dispatchedPick{}, false
	}
	session, named := strings.CutPrefix(args[2], "--name=")
	value, valued := strings.CutPrefix(args[3], "--value=")
	return dispatchedPick{session: session, value: value}, named && valued
}

func (f *fakeCtrl) Create(ctx context.Context, s gateway.CreateSession) (contracts.Result, error) {
	f.principals = append(f.principals, contracts.PrincipalFrom(ctx))
	if f.createErr != nil {
		return contracts.Result{}, f.createErr
	}
	f.created = append(f.created, s)
	f.live[s.Name] = true
	return contracts.Result{}, nil
}

func (f *fakeCtrl) Close(_ context.Context, name string, force bool) (contracts.Result, error) {
	f.closed = append(f.closed, closeCall{name: name, force: force})
	if f.closeErr != nil && !force {
		return contracts.Result{}, f.closeErr
	}
	delete(f.live, name)
	return contracts.Result{}, nil
}
func (f *fakeCtrl) Sessions() []contracts.SessionInfo          { return f.sessions }
func (f *fakeCtrl) Scrollback(string) []gateway.ScrollbackLine { return nil }
func (f *fakeCtrl) Resume(string) error                        { return nil }
func (f *fakeCtrl) Interrupt(name string) bool {
	f.interrupted = append(f.interrupted, name)
	return f.live[name]
}

func (f *fakeCtrl) Submit(name string, in gateway.Inbound) bool {
	return f.Send(context.Background(), name, in) == nil
}

func (f *fakeCtrl) Send(ctx context.Context, name string, in gateway.Inbound) error {
	f.principals = append(f.principals, contracts.PrincipalFrom(ctx))
	if f.sendErr != nil {
		return f.sendErr
	}
	if f.sessionGone || !f.live[name] {
		return gateway.ErrNoSession
	}
	f.submitted[name] = append(f.submitted[name], in)
	return nil
}

func (f *fakeCtrl) Pick(name, value string) bool {
	if !f.live[name] {
		return false
	}
	f.picked[name] = append(f.picked[name], value)
	return true
}
func (f *fakeCtrl) Repos(context.Context) ([]gateway.RepoRef, error) { return f.repos, nil }

func newTestRouter(t *testing.T) (*router, *fakeCtrl, *fakeClient) {
	t.Helper()
	return newTestRouterOn(t, emptyBindStore(t))
}

func newTestRouterOn(t *testing.T, binds *bindStore) (*router, *fakeCtrl, *fakeClient) {
	t.Helper()
	r, ctrl, c, _ := newTestRouterRenderingOn(t, binds)
	return r, ctrl, c
}

func newTestRouterRendering(t *testing.T) (*router, *fakeCtrl, *fakeClient, *fakeRender) {
	t.Helper()
	return newTestRouterRenderingOn(t, emptyBindStore(t))
}

func newTestRouterRenderingOn(t *testing.T, binds *bindStore) (*router, *fakeCtrl, *fakeClient, *fakeRender) {
	t.Helper()
	ctrl, c, f := newFakeCtrl(), &fakeClient{}, &fakeRender{}
	sinks := newSinks(testWiring(f), staticLevels(levelFull))
	names := &incarnationNames{}
	sinks.rooms.rememberProject = binds.RememberProject
	sinks.rooms.boundTo = binds.SessionsIn
	sinks.rooms.nameOf = func(incarnation string) string { return names.nameOf(incarnation, ctrl.Sessions) }
	sinks.rooms.incarnationOf = func(session string) string { return incarnationNamed(ctrl, session) }
	r := newRouter(func() gateway.SessionControl { return ctrl }, c, binds, sinks,
		testMessages(), testLog(),
		routerConfig{owner: "owner1", appID: "app1", contextMessages: 5, playbook: "pr-job"})
	return r, ctrl, c, f
}

func registerIncarnation(ctrl *fakeCtrl, name, channel, incarnation string) {
	ctrl.sessions = append(ctrl.sessions, contracts.SessionInfo{Name: name, ChannelID: channel, Incarnation: incarnation})
}

func projectEvent(project, incarnation string) contracts.Event {
	return contracts.Event{SessionIncarnation: incarnation, Body: contracts.ProjectEvent{Project: project}}
}

func ownerPing(text string) messageCreate {
	return messageCreate{
		ID: "m1", ChannelID: "c1", Content: text,
		Author:   dctl.Author{ID: "owner1", Username: "leo"},
		Mentions: []dctl.Author{{ID: "app1"}},
	}
}

func TestRoomWithoutProjectOpensItsSessionWithoutAMenu(t *testing.T) {
	r, ctrl, c := newTestRouter(t)
	ctrl.repos = []gateway.RepoRef{{Name: "herrscher", Local: true}, {Name: "Herrscherd/dctl"}}

	r.onMessage(context.Background(), ownerPing("fix the login bug"))

	if len(c.menus) != 0 {
		t.Fatalf("menus = %+v, want no project menu", c.menus)
	}
	if len(ctrl.created) != 1 || ctrl.created[0].ChannelID != "c1" || ctrl.created[0].Project != "" {
		t.Fatalf("created = %+v, want one session on c1 with no project yet", ctrl.created)
	}
	if r.binds.Session("c1") != ctrl.created[0].Name {
		t.Fatalf("binding = %q, want %q memorized for the channel", r.binds.Session("c1"), ctrl.created[0].Name)
	}
}

func TestRoomWithoutProjectReplaysThePingInItsSession(t *testing.T) {
	r, ctrl, _ := newTestRouter(t)
	ctrl.repos = []gateway.RepoRef{{Name: "herrscher", Local: true}}

	r.onMessage(context.Background(), ownerPing("fix the login bug"))

	got := ctrl.submitted[ctrl.created[0].Name]
	if len(got) != 1 || !strings.Contains(got[0].Text, "fix the login bug") {
		t.Fatalf("replayed %+v, want the ping delivered to the new session", got)
	}
}

func TestOpeningTurnOfAProjectlessRoomNamesTheChooseProjectSkill(t *testing.T) {
	r, ctrl, _ := newTestRouter(t)

	r.onMessage(context.Background(), ownerPing("fix the login bug"))

	got := ctrl.submitted[ctrl.created[0].Name]
	if len(got) != 1 || got[0].Context.Playbook != chooseProjectPlaybook {
		t.Fatalf("opening turn = %+v, want the %q skill named", got, chooseProjectPlaybook)
	}
}

func TestOpeningTurnOfARoomWithAProjectNamesTheConfiguredPlaybook(t *testing.T) {
	r, ctrl, _ := newTestRouter(t)
	rememberProject(t, r.binds, "c1")

	r.onMessage(context.Background(), ownerPing("fix the login bug"))

	got := ctrl.submitted[ctrl.created[0].Name]
	if len(got) != 1 || got[0].Context.Playbook != "pr-job" {
		t.Fatalf("opening turn = %+v, want the configured playbook named", got)
	}
}

func TestAskAcksThePingItIsAnswering(t *testing.T) {
	r, ctrl, _, f := newTestRouterRendering(t)
	ctrl.repos = []gateway.RepoRef{{Name: "herrscher", Local: true}}

	r.onMessage(context.Background(), ownerPing("fix the login bug"))

	if len(f.reacted) != 1 || f.reacted[0] != englishHead(headAck) {
		t.Fatalf("reacted = %v, want one %q on the ping that asked the question", f.reacted, englishHead(headAck))
	}
	s := r.sinks.at("c1")
	s.handle(contracts.Event{Body: contracts.HumanEvent{}})
	if len(f.reacted) != 1 {
		t.Fatalf("reacted = %v, want the ack not to be repeated by the turn", f.reacted)
	}
	s.handle(contracts.Event{Body: contracts.ReplyEvent{Text: "done"}})
	if len(f.unreacted) != 1 || f.unreacted[0] != englishHead(headAck) {
		t.Fatalf("unreacted = %v, want the ack cleared once at turn end", f.unreacted)
	}
}

func TestAckResolvesToAFailureWhenTheSessionCannotBeCreated(t *testing.T) {
	r, ctrl, _, f := newTestRouterRendering(t)
	ctrl.repos = []gateway.RepoRef{{Name: "herrscher", Local: true}}
	ctrl.createErr = errors.New("no home set")
	rememberProject(t, r.binds, "c1")

	r.onMessage(context.Background(), ownerPing("répare le login sur herrscher"))

	if len(f.reacted) != 2 || f.reacted[1] != englishHead(headFail) {
		t.Fatalf("reacted = %v, want a %s once the session failed to start", f.reacted, englishHead(headFail))
	}
	if len(f.posts) != 1 || strings.Contains(f.posts[0], "no home set") || !strings.Contains(f.posts[0], "could not open the session") {
		t.Fatalf("posts = %v, want the generic failure without the daemon's unexplained detail", f.posts)
	}
}

func TestBoundRoomOpensItsSessionOnItsProject(t *testing.T) {
	r, ctrl, c := newTestRouter(t)
	rememberProject(t, r.binds, "c1")

	r.onMessage(context.Background(), ownerPing("fix the login bug"))

	if len(c.menus) != 0 {
		t.Fatalf("menus = %+v, want no menu for a room that has its project", c.menus)
	}
	if len(ctrl.created) != 1 || ctrl.created[0].Project != "herrscher" || ctrl.created[0].ChannelID != "c1" {
		t.Fatalf("created = %+v, want one session on c1 with the room's project", ctrl.created)
	}
}

func TestProjectEventRemembersTheRoomProject(t *testing.T) {
	r, ctrl, _ := newTestRouter(t)
	r.onMessage(context.Background(), ownerPing("fix the login bug"))
	registerIncarnation(ctrl, ctrl.created[0].Name, "c1", "inc-c1")

	r.sinks.at("c1").handle(projectEvent("herrscher", "inc-c1"))

	if got := r.binds.Repo("c1"); got != "local:herrscher" {
		t.Fatalf("Repo(c1) = %q, want the project the session chose remembered for the room", got)
	}
}

func TestProjectEventFromAnotherRoomIsIgnored(t *testing.T) {
	r, ctrl, _ := newTestRouter(t)
	requireNoError(t, r.binds.Bind("c2", "ch-c2"))
	registerIncarnation(ctrl, "ch-c2", "c2", "inc-c2")

	r.sinks.at("c1").handle(projectEvent("dctl", "inc-c2"))

	if got := r.binds.Repo("c1"); got != "" {
		t.Fatalf("Repo(c1) = %q, want a session of another room to pick nothing here", got)
	}
}

func TestProjectEventFromAnUnboundRoomIsIgnored(t *testing.T) {
	r, _, _ := newTestRouter(t)

	r.sinks.at("c1").handle(projectEvent("dctl", "inc-unknown"))

	if got := r.binds.Repo("c1"); got != "" {
		t.Fatalf("Repo(c1) = %q, want an unbound room to remember nothing from an unknown session", got)
	}
}

func TestPlaybookReachesTheSessionOnceAfterItsProjectIsChosen(t *testing.T) {
	r, ctrl, _ := newTestRouter(t)
	r.onMessage(context.Background(), ownerPing("fix the login bug"))
	name := ctrl.created[0].Name
	registerIncarnation(ctrl, name, "c1", "inc-c1")
	if got := ctrl.submitted[name][0].Context.Playbook; got != chooseProjectPlaybook {
		t.Fatalf("first turn playbook = %q, want %q for a session without project", got, chooseProjectPlaybook)
	}

	r.sinks.at("c1").handle(projectEvent("herrscher", "inc-c1"))
	second := ownerPing("now the tests")
	second.ID = "m2"
	r.onMessage(context.Background(), second)
	if got := ctrl.submitted[name][1].Context.Playbook; got != "pr-job" {
		t.Fatalf("turn after the pick playbook = %q, want the configured playbook", got)
	}

	third := ownerPing("and the docs")
	third.ID = "m3"
	r.onMessage(context.Background(), third)
	if got := ctrl.submitted[name][2].Context.Playbook; got != "" {
		t.Fatalf("second turn after the pick playbook = %q, want the playbook once only", got)
	}
}

func TestProjectEventFromAnOldIncarnationOfARelaunchedSessionIsIgnored(t *testing.T) {
	r, ctrl, _ := newTestRouter(t)
	r.onMessage(context.Background(), ownerPing("fix the login bug"))
	name := ctrl.created[0].Name
	registerIncarnation(ctrl, name, "c1", "inc-old")
	r.sinks.at("c1").handle(projectEvent("herrscher", "inc-old"))

	delete(ctrl.live, name)
	ctrl.sessions = []contracts.SessionInfo{{Name: name, ChannelID: "c1", Incarnation: "inc-new"}}
	r.sinks.at("c1").handle(projectEvent("dctl", "inc-old"))
	if got := r.binds.Repo("c1"); got != projectValue("herrscher") {
		t.Fatalf("Repo(c1) = %q, want the old incarnation of the relaunched session to change nothing", got)
	}

	r.sinks.at("c1").handle(projectEvent("dctl", "inc-new"))
	if got := r.binds.Repo("c1"); got != projectValue("dctl") {
		t.Fatalf("Repo(c1) = %q, want the current incarnation of the relaunched session to be accepted", got)
	}
}

func TestProjectChangeOfASessionThatAlreadyHasAProjectDoesNotArmThePlaybook(t *testing.T) {
	r, ctrl, _ := newTestRouter(t)
	r.onMessage(context.Background(), ownerPing("fix the login bug"))
	name := ctrl.created[0].Name
	registerIncarnation(ctrl, name, "c1", "inc-c1")
	r.sinks.at("c1").handle(projectEvent("herrscher", "inc-c1"))
	second := ownerPing("now the tests")
	second.ID = "m2"
	r.onMessage(context.Background(), second)
	if got := ctrl.submitted[name][1].Context.Playbook; got != "pr-job" {
		t.Fatalf("turn after the first pick playbook = %q, want the configured playbook", got)
	}

	r.sinks.at("c1").handle(projectEvent("dctl", "inc-c1"))
	third := ownerPing("switch to dctl")
	third.ID = "m3"
	r.onMessage(context.Background(), third)

	if got := ctrl.submitted[name][2].Context.Playbook; got != "" {
		t.Fatalf("turn after a project change playbook = %q, want none for a room that already had a project", got)
	}
	if got := r.binds.Repo("c1"); got != projectValue("dctl") {
		t.Fatalf("Repo(c1) = %q, want the changed project remembered", got)
	}
}

func TestPlaybookIsRearmedWhenTheTurnThatCarriesItFailsToSend(t *testing.T) {
	r, ctrl, _ := newTestRouter(t)
	r.onMessage(context.Background(), ownerPing("fix the login bug"))
	name := ctrl.created[0].Name
	registerIncarnation(ctrl, name, "c1", "inc-c1")
	r.sinks.at("c1").handle(projectEvent("herrscher", "inc-c1"))

	ctrl.sendErr = errors.New("core refused the turn")
	second := ownerPing("now the tests")
	second.ID = "m2"
	r.onMessage(context.Background(), second)
	ctrl.sendErr = nil

	third := ownerPing("and the docs")
	third.ID = "m3"
	r.onMessage(context.Background(), third)
	if got := ctrl.submitted[name][1].Context.Playbook; got != "pr-job" {
		t.Fatalf("turn after a failed send playbook = %q, want the playbook carried by the next delivered turn", got)
	}
}

type gatedCreate struct {
	*fakeCtrl

	entered chan struct{}
	release chan struct{}
	once    sync.Once
}

func (g *gatedCreate) Create(ctx context.Context, s gateway.CreateSession) (contracts.Result, error) {
	g.once.Do(func() {
		close(g.entered)
		<-g.release
	})
	return g.fakeCtrl.Create(ctx, s)
}

func TestConcurrentPingsInANewRoomCreateOneSession(t *testing.T) {
	r, ctrl, _ := newTestRouter(t)
	gate := &gatedCreate{fakeCtrl: ctrl, entered: make(chan struct{}), release: make(chan struct{})}
	r.ctrl = func() gateway.SessionControl { return gate }
	first, second := ownerPing("fix the login bug"), ownerPing("now the tests")
	second.ID = "m2"

	firstDone := make(chan struct{})
	go func() {
		defer close(firstDone)
		r.onMessage(context.Background(), first)
	}()
	<-gate.entered
	secondDone := make(chan struct{})
	go func() {
		defer close(secondDone)
		r.onMessage(context.Background(), second)
	}()
	close(gate.release)
	<-firstDone
	<-secondDone

	if len(ctrl.created) != 1 {
		t.Fatalf("created = %+v, want one session for two pings in a new room", ctrl.created)
	}
	got := ctrl.submitted[ctrl.created[0].Name]
	if len(got) != 2 || !strings.Contains(got[0].Text, "fix the login bug") || !strings.Contains(got[1].Text, "now the tests") {
		t.Fatalf("submitted = %+v, want both pings delivered to the one session in order", got)
	}
}

func TestNextSessionInARoomUsesTheProjectTheSessionChose(t *testing.T) {
	r, ctrl, _ := newTestRouter(t)
	r.onMessage(context.Background(), ownerPing("fix the login bug"))
	registerIncarnation(ctrl, ctrl.created[0].Name, "c1", "inc-c1")
	r.sinks.at("c1").handle(projectEvent("herrscher", "inc-c1"))
	delete(ctrl.live, ctrl.created[0].Name)

	r.onMessage(context.Background(), ownerPing("now the tests"))

	if len(ctrl.created) != 2 || ctrl.created[1].Project != "herrscher" {
		t.Fatalf("created = %+v, want the next session on the remembered project", ctrl.created)
	}
}

func TestAmbientRoomWithoutPersonaIsRefusedAndLogged(t *testing.T) {
	var logs bytes.Buffer
	log := slog.New(slog.NewTextHandler(&logs, nil))
	binds := bindStoreInMode(t, ambientMode)
	ctrl, c := newFakeCtrl(), &fakeClient{}
	ctrl.repos = []gateway.RepoRef{{Name: "herrscher", Local: true}}
	rememberProject(t, binds, "c1")
	wiring := testWiring(&fakeRender{})
	wiring.log = log
	sinks := newSinks(wiring, staticLevels(levelSilent))
	r := newRouter(func() gateway.SessionControl { return ctrl }, c, binds, sinks, testMessages(), log,
		routerConfig{appID: "app1", access: accessSettings{users: newIDSet("*")}, address: defaultAddress("app1"), scope: defaultScope()})

	r.onMessage(context.Background(), guildPing("u1", "bonjour à tous", false))

	if len(ctrl.created) != 0 {
		t.Fatalf("created = %+v, want an ambient room without a persona to answer nothing", ctrl.created)
	}
	if !strings.Contains(logs.String(), "ambient room refused") || !strings.Contains(logs.String(), "channel=c1") {
		t.Fatalf("logs = %q, want a warning naming the ambient room", logs.String())
	}
}

func TestAmbientRoomWithAPersonaAnswersWithoutBeingAddressed(t *testing.T) {
	r, ctrl := newGuildRouterOn(t, bindStoreInMode(t, ambientMode), func(c *routerConfig) { c.agent = "persona" })
	rememberProject(t, r.binds, "c1")

	r.onMessage(context.Background(), guildPing("u1", "bonjour à tous", false))

	if len(ctrl.created) != 1 || ctrl.created[0].Agent != "persona" {
		t.Fatalf("created = %+v, want the ambient room answered under its persona", ctrl.created)
	}
}

func TestKnownChannelSubmitsDirectly(t *testing.T) {
	r, ctrl, c := newTestRouter(t)
	ctrl.live["ch-c1"] = true
	if err := r.binds.Bind("c1", "ch-c1"); err != nil {
		t.Fatal(err)
	}
	r.onMessage(context.Background(), ownerPing("another one"))

	if len(c.menus) != 0 {
		t.Fatalf("a bound channel still asked: %+v", c.menus)
	}
	if got := ctrl.submitted["ch-c1"]; len(got) != 1 || !strings.Contains(got[0].Text, "another one") {
		t.Fatalf("submitted = %+v", got)
	}
}

func TestNonTriggerMessagesAreIgnored(t *testing.T) {
	r, ctrl, c := newTestRouter(t)
	r.onMessage(context.Background(), messageCreate{
		ID: "m9", ChannelID: "c1", Content: "just chatting",
		Author: dctl.Author{ID: "someone-else"},
	})
	if len(c.menus) != 0 || len(ctrl.created) != 0 || len(ctrl.submitted) != 0 {
		t.Fatal("a non-trigger message reached the core")
	}
}

func TestStaleBindingIsReplacedByANewSession(t *testing.T) {
	r, ctrl, _ := newTestRouter(t)
	if err := r.binds.Bind("c1", "ch-gone"); err != nil {
		t.Fatal(err)
	}

	r.onMessage(context.Background(), ownerPing("hello?"))

	if len(ctrl.created) != 1 || r.binds.Session("c1") != ctrl.created[0].Name {
		t.Fatalf("created = %+v, binding = %q, want the stale binding replaced by a new session", ctrl.created, r.binds.Session("c1"))
	}
}

func TestChoicePickResolvesTheChannelToItsSession(t *testing.T) {
	r, ctrl, _ := newTestRouter(t)
	ctrl.live["ch-c1"] = true
	if err := r.binds.Bind("c1", "ch-c1"); err != nil {
		t.Fatal(err)
	}
	if msg := r.onChoicePick(context.Background(), "c1", "", true, "yes"); msg != "" {
		t.Fatalf("pick on a bound channel = %q, want it to land", msg)
	}
	if got := ctrl.picked["ch-c1"]; len(got) != 1 || got[0] != "yes" {
		t.Fatalf("picked = %v, want the bound session to receive it", ctrl.picked)
	}

	ctrl.live["demo"] = true
	ctrl.sessions = []contracts.SessionInfo{{Name: "demo", ChannelID: "c9"}}
	if msg := r.onChoicePick(context.Background(), "c9", "", true, "no"); msg != "" {
		t.Fatalf("pick on a command-created session = %q, want it to land", msg)
	}
	if got := ctrl.picked["demo"]; len(got) != 1 || got[0] != "no" {
		t.Fatalf("picked = %v, want demo to receive it", ctrl.picked)
	}
}

func TestProjectNamedInAMessageDoesNotPickTheRoomProject(t *testing.T) {
	r, ctrl, _ := newTestRouter(t)
	ctrl.repos = []gateway.RepoRef{{Name: "herrscher", Local: true}, {Name: "Herrscherd/dctl"}}

	r.onMessage(context.Background(), ownerPing("le bug d'auth de herrscher, tu vois ?"))

	if len(ctrl.created) != 1 || ctrl.created[0].Project != "" {
		t.Fatalf("created = %+v, want the session opened without a project: a name in the text picks nothing", ctrl.created)
	}
}

func recordWith(logs, message string) string {
	for _, line := range strings.Split(logs, "\n") {
		if strings.Contains(line, message) {
			return line
		}
	}
	return ""
}

func TestForkReusesTheCheckoutRatherThanCloningAgain(t *testing.T) {
	r, ctrl, c := newTestRouter(t)
	ctrl.live["ch-c1"] = true
	ctrl.sessions = []contracts.SessionInfo{{Name: "ch-c1", ChannelID: "c1", Project: "dctl"}}
	c.nextThreadID = "t1"
	if err := r.binds.Bind("c1", "ch-c1"); err != nil {
		t.Fatal(err)
	}

	r.onMessage(context.Background(), ownerPing("en privé stp"))

	if spec := ctrl.created[0]; spec.Project != "dctl" || spec.Clone != "" {
		t.Fatalf("spec = %+v, want the existing checkout, not a fresh clone", spec)
	}
}

func TestForkWithNothingToInheritStaysInTheChannel(t *testing.T) {
	r, ctrl, c := newTestRouter(t)
	ctrl.live["ch-c1"] = true
	ctrl.sessions = []contracts.SessionInfo{{Name: "ch-c1", ChannelID: "c1"}}
	c.nextThreadID = "t1"
	if err := r.binds.Bind("c1", "ch-c1"); err != nil {
		t.Fatal(err)
	}

	r.onMessage(context.Background(), ownerPing("ouvre un fil pour ça"))

	if len(c.threads) != 0 {
		t.Fatalf("threads = %+v, want none, there was no repo to start one on", c.threads)
	}
	if got := ctrl.submitted["ch-c1"]; len(got) != 1 {
		t.Fatalf("submitted = %+v, want the ping still answered in the channel", got)
	}
}

func TestPickOnADeadSessionReportsIt(t *testing.T) {
	r, _, _ := newTestRouter(t)
	if err := r.binds.Bind("c1", "ch-dead"); err != nil {
		t.Fatal(err)
	}
	if msg := r.onChoicePick(context.Background(), "ch-dead", "", true, "yes"); msg == "" {
		t.Fatal("a pick on a dead session must tell the operator, not fail silently")
	}
}

func TestABindFailureIsSaidInTheSessionLanguage(t *testing.T) {
	r, ctrl, _ := newTestRouter(t)
	ctrl.sessions = []contracts.SessionInfo{{Name: "demo", ChannelID: "c1", Language: i18n.French}}
	notice := contracts.Notice{Code: contracts.CodeSessionLimit, Args: []contracts.Arg{contracts.Count(2)}}
	ctrl.createErr = refusedSendError{notice: notice}
	got := r.bind(context.Background(), ctrl, job{conv: "c1", parent: "c1", slot: "c1"}, "herrscher", messageCreate{})
	if want := testMessages().in(i18n.French).noticeText(i18n.French, notice); got != want {
		t.Fatalf("bind failure = %q, want %q", got, want)
	}
}

func TestABotMessageRefusedByTheCoreJournalsNoErrorText(t *testing.T) {
	const secret = "core-socket-secret"
	r, ctrl, _ := newTestRouter(t)
	var logs bytes.Buffer
	r.log = bufferLog(&logs)
	ctrl.sendErr = errors.New(secret)
	r.sendToBound(context.Background(), ctrl, "s1", "c1", messageCreate{ChannelID: "c1", Author: dctl.Author{Bot: true}}, false)
	if strings.Contains(logs.String(), secret) {
		t.Fatalf("journal = %q, want no error text", logs.String())
	}
	if !strings.Contains(logs.String(), "err.types=") {
		t.Fatalf("journal = %q, want the error type", logs.String())
	}
}

func TestABufferedBotMessageRefusedByTheCoreJournalsNoErrorText(t *testing.T) {
	const secret = "core-socket-secret"
	r, _, _ := newTestRouter(t)
	var logs bytes.Buffer
	r.log = bufferLog(&logs)
	r.undelivered(context.Background(), "c1", "s1", true, errors.New(secret))
	if strings.Contains(logs.String(), secret) {
		t.Fatalf("journal = %q, want no error text", logs.String())
	}
	if !strings.Contains(logs.String(), "err.types=") {
		t.Fatalf("journal = %q, want the error type", logs.String())
	}
}

func TestChoiceGoneSpeaksTheConversationLanguage(t *testing.T) {
	r, ctrl, _ := newTestRouter(t)
	sessionLanguageOf(ctrl, "c1", i18n.French)
	r.ctrl = func() gateway.SessionControl { return nil }
	got := r.onChoicePick(context.Background(), "c1", "u7", true, "yes")
	want := testMessages().in(i18n.French).say("discord.choice.gone", nil)
	english := testMessages().say("discord.choice.gone", nil)
	if want == english {
		t.Fatalf("the French and English texts are equal (%q), the test cannot tell them apart", want)
	}
	if got != want {
		t.Fatalf("got %q, want the French %q", got, want)
	}
	if got == "discord.choice.gone" || strings.Contains(got, "discord.") {
		t.Fatalf("got %q, want the localized text, not the raw key", got)
	}
}
