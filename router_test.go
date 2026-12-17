package discord

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/dctl"
	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
)

type fakeCtrl struct {
	repos       []contracts.RepoRef
	sessions    []contracts.SessionInfo
	created     []contracts.CreateSession
	submitted   map[string][]contracts.Inbound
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
		submitted: make(map[string][]contracts.Inbound),
		live:      make(map[string]bool),
		picked:    make(map[string][]string),
	}
}

func (f *fakeCtrl) Dispatch(ctx context.Context, args []string) (contracts.Result, error) {
	if isProjectList(args) {
		return contracts.DataResult(f.projectsJSON()), nil
	}
	if pick, isPick := pickOperands(args); isPick {
		f.principals = append(f.principals, contracts.PrincipalFrom(ctx))
		if !f.Pick(pick.session, pick.value) {
			return contracts.Result{}, errNoPendingPick
		}
	}
	return f.dispatched, f.dispatchErr
}

var errNoPendingPick = errors.New("no choice is pending in this session")

func isProjectList(args []string) bool {
	return len(args) == 3 && args[0] == projectCommand && args[1] == listVerb && args[2] == jsonFlag
}

func (f *fakeCtrl) projectsJSON() string {
	projects := make([]contracts.ProjectInfo, 0, len(f.repos))
	for _, repo := range f.repos {
		projects = append(projects, contracts.ProjectInfo{Name: repo.Name})
	}
	raw, err := json.Marshal(projects)
	if err != nil {
		return ""
	}
	return string(raw)
}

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

func (f *fakeCtrl) Create(ctx context.Context, s contracts.CreateSession) (contracts.Result, error) {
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
func (f *fakeCtrl) Sessions() []contracts.SessionInfo            { return f.sessions }
func (f *fakeCtrl) Scrollback(string) []contracts.ScrollbackLine { return nil }
func (f *fakeCtrl) Resume(string) error                          { return nil }
func (f *fakeCtrl) Interrupt(name string) bool {
	f.interrupted = append(f.interrupted, name)
	return f.live[name]
}

func (f *fakeCtrl) Submit(name string, in contracts.Inbound) bool {
	return f.Send(context.Background(), name, in) == nil
}

func (f *fakeCtrl) Send(ctx context.Context, name string, in contracts.Inbound) error {
	f.principals = append(f.principals, contracts.PrincipalFrom(ctx))
	if f.sendErr != nil {
		return f.sendErr
	}
	if f.sessionGone || !f.live[name] {
		return contracts.ErrNoSession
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
func (f *fakeCtrl) Repos(context.Context) ([]contracts.RepoRef, error) { return f.repos, nil }

func newTestRouter(t *testing.T) (*router, *fakeCtrl, *fakeClient) {
	t.Helper()
	r, ctrl, c, _ := newTestRouterRendering(t)
	return r, ctrl, c
}

func newTestRouterRendering(t *testing.T) (*router, *fakeCtrl, *fakeClient, *fakeRender) {
	t.Helper()
	ctrl, c, f := newFakeCtrl(), &fakeClient{}, &fakeRender{}
	binds := newBindStore(filepath.Join(t.TempDir(), "router.json"), testLog())
	r := newRouter(func() contracts.SessionControl { return ctrl }, c, binds,
		newSinks(testRun(), f, staticLevels("full"), "", false, testMessages(), testLog()),
		testMessages(), testLog(),
		routerConfig{owner: "owner1", appID: "app1", contextMessages: 5, playbook: "pr-job"})
	return r, ctrl, c, f
}

func ownerPing(text string) messageCreate {
	return messageCreate{
		ID: "m1", ChannelID: "c1", Content: text,
		Author:   dctl.Author{ID: "owner1", Username: "leo"},
		Mentions: []dctl.Author{{ID: "app1"}},
	}
}

func TestUnknownChannelAsksWhichRepo(t *testing.T) {
	r, ctrl, c := newTestRouter(t)
	ctrl.repos = []contracts.RepoRef{{Name: "herrscher", Local: true}, {Name: "Herrscherd/dctl"}}

	r.onMessage(context.Background(), ownerPing("fix the login bug"))

	if len(c.menus) != 1 || c.menus[0].customID != BindCustomID("c1") {
		t.Fatalf("menus = %+v, want one bind menu for c1", c.menus)
	}
	if len(ctrl.created) != 0 {
		t.Fatal("a session was created before the operator picked a repo")
	}
}

func TestAskAcksThePingItIsAnswering(t *testing.T) {
	r, ctrl, _, f := newTestRouterRendering(t)
	ctrl.repos = []contracts.RepoRef{{Name: "herrscher", Local: true}}

	r.onMessage(context.Background(), ownerPing("fix the login bug"))

	if len(f.reacted) != 1 || f.reacted[0] != englishHead(headAck) {
		t.Fatalf("reacted = %v, want one %q on the ping that asked the question", f.reacted, englishHead(headAck))
	}
	r.onBindPick(context.Background(), "c1", "", "local:herrscher")
	s := r.sinks.at("c1")
	s.handle(contracts.Event{T: "human"})
	if len(f.reacted) != 1 {
		t.Fatalf("reacted = %v, want the ack not to be repeated by the turn", f.reacted)
	}
	s.handle(contracts.Event{T: "reply", Text: "done", Done: true})
	if len(f.unreacted) != 1 || f.unreacted[0] != englishHead(headAck) {
		t.Fatalf("unreacted = %v, want the ack cleared once at turn end", f.unreacted)
	}
}

func TestAckResolvesToAFailureWhenTheMenuCannotBePosted(t *testing.T) {
	r, ctrl, c, f := newTestRouterRendering(t)
	ctrl.repos = []contracts.RepoRef{{Name: "herrscher", Local: true}}
	c.menuErr = errors.New("missing permissions")

	r.onMessage(context.Background(), ownerPing("une question générale"))

	if len(f.reacted) != 2 || f.reacted[0] != englishHead(headAck) || f.reacted[1] != englishHead(headFail) {
		t.Fatalf("reacted = %v, want the %s replaced by a %s", f.reacted, englishHead(headAck), englishHead(headFail))
	}
	if len(f.unreacted) != 1 || f.unreacted[0] != englishHead(headAck) {
		t.Fatalf("unreacted = %v, want the pending mark cleared", f.unreacted)
	}
	if len(f.posts) != 1 || !strings.Contains(f.posts[0], "project menu") {
		t.Fatalf("posts = %v, want the reason said in the channel", f.posts)
	}
	r.mu.Lock()
	_, still := r.pending["c1"]
	r.mu.Unlock()
	if still {
		t.Error("a ping buffered for a menu that was never posted can never be replayed")
	}
}

func TestAckResolvesToAFailureWhenTheSessionCannotBeCreated(t *testing.T) {
	r, ctrl, _, f := newTestRouterRendering(t)
	ctrl.repos = []contracts.RepoRef{{Name: "herrscher", Local: true}}
	ctrl.createErr = errors.New("no home set")
	requireNoError(t, r.binds.SetRepo("c1", "local:herrscher"))

	r.onMessage(context.Background(), ownerPing("répare le login sur herrscher"))

	if len(f.reacted) != 2 || f.reacted[1] != englishHead(headFail) {
		t.Fatalf("reacted = %v, want a %s once the session failed to start", f.reacted, englishHead(headFail))
	}
	if len(f.posts) != 1 || strings.Contains(f.posts[0], "no home set") || !strings.Contains(f.posts[0], "could not open the session") {
		t.Fatalf("posts = %v, want the generic failure without the daemon's unexplained detail", f.posts)
	}
}

func TestPickCreatesBindsAndReplaysTheMessage(t *testing.T) {
	r, ctrl, _ := newTestRouter(t)
	ctrl.repos = []contracts.RepoRef{{Name: "herrscher", Local: true}}
	r.onMessage(context.Background(), ownerPing("fix the login bug"))

	r.onBindPick(context.Background(), "c1", "", "local:herrscher")

	if len(ctrl.created) != 1 {
		t.Fatalf("created = %+v, want one session", ctrl.created)
	}
	spec := ctrl.created[0]
	if spec.ChannelID != "c1" || spec.Project != "herrscher" || spec.Clone != "" {
		t.Fatalf("spec = %+v, want the channel adopted and a local project", spec)
	}
	got := ctrl.submitted[spec.Name]
	if len(got) != 1 || !strings.Contains(got[0].Text, "fix the login bug") {
		t.Fatalf("buffered message not replayed: %+v", got)
	}
	if got[0].Context.Playbook != "pr-job" {
		t.Fatalf("playbook not named in the opening turn: %q", got[0].Context.Playbook)
	}
	if r.binds.Session("c1") != spec.Name {
		t.Fatalf("binding = %q, want %q memorized for the channel", r.binds.Session("c1"), spec.Name)
	}
}

func TestRemotePickIsRefused(t *testing.T) {
	r, ctrl, _ := newTestRouter(t)
	ctrl.repos = []contracts.RepoRef{{Name: "Herrscherd/dctl"}}
	r.onMessage(context.Background(), ownerPing("bug"))

	if failure := r.onBindPick(context.Background(), "c1", "", "remote:Herrscherd/dctl"); failure == "" {
		t.Fatal("a remote pick was accepted, want only the projects the menu offers")
	}
	if len(ctrl.created) != 0 {
		t.Fatalf("created = %+v, want no session for a refused pick", ctrl.created)
	}
}

func TestProjectChoiceIsRememberedForTheRoom(t *testing.T) {
	r, ctrl, c := newTestRouter(t)
	ctrl.repos = []contracts.RepoRef{{Name: "herrscher", Local: true}, {Name: "Herrscherd/dctl"}}
	ctx := context.Background()

	r.onMessage(ctx, ownerPing("fix the login bug"))
	r.onBindPick(ctx, "c1", "owner1", "local:herrscher")
	if got := r.binds.Repo("c1"); got != "local:herrscher" {
		t.Fatalf("Repo(c1) = %q, want the pick remembered for the room", got)
	}

	delete(ctrl.live, ctrl.created[0].Name)
	r.onMessage(ctx, ownerPing("now the tests"))

	if len(c.menus) != 1 {
		t.Fatalf("menus = %+v, want the project asked once per room", c.menus)
	}
	if len(ctrl.created) != 2 || ctrl.created[1].Project != "herrscher" {
		t.Fatalf("created = %+v, want a new session on the remembered project", ctrl.created)
	}
}

func TestAmbientRoomWithoutPersonaIsRefusedAndLogged(t *testing.T) {
	var logs bytes.Buffer
	log := slog.New(slog.NewTextHandler(&logs, nil))
	binds := newBindStore(filepath.Join(t.TempDir(), "router.json"), log)
	requireNoError(t, binds.SetMode("c1", ambientMode))
	ctrl, c := newFakeCtrl(), &fakeClient{}
	ctrl.repos = []contracts.RepoRef{{Name: "herrscher", Local: true}}
	requireNoError(t, binds.SetRepo("c1", "local:herrscher"))
	sinks := newSinks(testRun(), &fakeRender{}, staticLevels("silent"), "", false, testMessages(), log)
	r := newRouter(func() contracts.SessionControl { return ctrl }, c, binds, sinks, testMessages(), log,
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
	r, ctrl := newGuildRouter(t, func(c *routerConfig) { c.agent = "persona" })
	requireNoError(t, r.binds.SetRepo("c1", "local:herrscher"))
	requireNoError(t, r.binds.SetMode("c1", ambientMode))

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

func TestStaleBindingIsDroppedAndReAsked(t *testing.T) {
	r, ctrl, c := newTestRouter(t)
	ctrl.repos = []contracts.RepoRef{{Name: "herrscher", Local: true}}
	if err := r.binds.Bind("c1", "ch-gone"); err != nil {
		t.Fatal(err)
	}
	r.onMessage(context.Background(), ownerPing("hello?"))

	if r.binds.Session("c1") != "" {
		t.Fatal("stale binding survived a failed Send")
	}
	if len(c.menus) != 1 {
		t.Fatalf("menus = %+v, want the repo question re-asked", c.menus)
	}
}

func TestSecondPingReplacesTheBufferedMessage(t *testing.T) {
	r, ctrl, _ := newTestRouter(t)
	ctrl.repos = []contracts.RepoRef{{Name: "herrscher", Local: true}}
	r.onMessage(context.Background(), ownerPing("first"))
	r.onMessage(context.Background(), ownerPing("second"))
	r.onBindPick(context.Background(), "c1", "", "local:herrscher")

	got := ctrl.submitted[ctrl.created[0].Name]
	if len(got) != 1 || !strings.Contains(got[0].Text, "second") || strings.Contains(got[0].Text, "first") {
		t.Fatalf("replayed %+v, want only the newest ping", got)
	}
}

func TestNoReposTellsTheOperator(t *testing.T) {
	r, _, c := newTestRouter(t)
	r.onMessage(context.Background(), ownerPing("fix it"))
	if len(c.menus) != 0 {
		t.Fatalf("an empty repo list still posted a menu: %+v", c.menus)
	}
	if len(c.sent) != 1 || c.sent[0].channel != "c1" {
		t.Fatalf("sent = %+v, want one explanation in the pinged channel", c.sent)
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

func TestNamedProjectSkipsTheMenu(t *testing.T) {
	r, ctrl, c := newTestRouter(t)
	ctrl.repos = []contracts.RepoRef{{Name: "herrscher", Local: true}, {Name: "Herrscherd/dctl"}}

	r.onMessage(context.Background(), ownerPing("issue sur dctl"))

	if len(c.menus) != 0 {
		t.Fatalf("menus = %+v, want no menu when the ping names its project", c.menus)
	}
	if len(ctrl.created) != 1 || ctrl.created[0].Project != "Herrscherd/dctl" {
		t.Fatalf("created = %+v, want a session on the named project", ctrl.created)
	}
	if got := ctrl.submitted[ctrl.created[0].Name]; len(got) != 1 || !strings.Contains(got[0].Text, "issue sur dctl") {
		t.Fatalf("submitted = %+v, want the ping handed to the new session", got)
	}
	if got := r.binds.Repo("c1"); got != "local:Herrscherd/dctl" {
		t.Fatalf("Repo(c1) = %q, want the named project remembered for the room", got)
	}
}

func TestProjectNamedInMatchesNameRepoOrNothing(t *testing.T) {
	projects := []contracts.ProjectInfo{
		{Name: "karamon", Repos: []string{"vskstudio/karamon", "vskstudio/karamon-launcher"}},
		{Name: "herrscher", Abbrev: "hsr", Repos: []string{"Herrscherd/herrscher"}},
	}
	cases := []struct {
		text string
		want string
	}{
		{"<@1515413309166457013> issue sur karamon", "karamon"},
		{"le launcher karamon-launcher plante", "karamon"},
		{"regarde Herrscherd/herrscher", "herrscher"},
		{"hsr plante", ""},
		{"<@karamon> une question", ""},
		{"karamon et herrscher", ""},
		{"une question générale", ""},
	}
	for _, tc := range cases {
		got, found := projectNamedIn(tc.text, projects)
		if found != (tc.want != "") || got.Name != tc.want {
			t.Errorf("projectNamedIn(%q) = %q, %v, want %q", tc.text, got.Name, found, tc.want)
		}
	}
}

func TestAmbiguousRepoStillAsks(t *testing.T) {
	r, ctrl, c := newTestRouter(t)
	ctrl.repos = []contracts.RepoRef{{Name: "herrscher", Local: true}, {Name: "Herrscherd/dctl"}}

	r.onMessage(context.Background(), ownerPing("aligne herrscher et dctl"))

	if len(c.menus) != 1 {
		t.Fatalf("menus = %+v, want the question asked", c.menus)
	}
	if len(ctrl.created) != 0 {
		t.Fatalf("created = %+v, want nothing before the operator picks", ctrl.created)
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
	got := r.bind(context.Background(), ctrl, job{conv: "c1", parent: "c1", slot: "c1"}, "local:x", messageCreate{}, false)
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
	r.sendToBound(context.Background(), ctrl, "s1", "c1", messageCreate{ChannelID: "c1", Author: dctl.Author{Bot: true}}, false, false)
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
	r.ctrl = func() contracts.SessionControl { return nil }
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
