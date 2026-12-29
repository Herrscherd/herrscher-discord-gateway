package discord

import (
	"context"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/Herrscherd/dctl"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher-contracts/i18n"
)

type outMsg struct{ channel, content string }

type outMenu struct{ channel, content, customID string }

type outEdit struct{ channel, id, content string }

type outReply struct{ channel, to, content string }

type outReact struct{ channel, msg, emoji string }

type outPin struct{ channel, msg string }

type fakeClient struct {
	sent       []outMsg
	replied    []outReply
	reacted    []outReact
	menus      []outMenu
	menuErr    error
	sendErr    error
	sendErrAt  int
	sends      int
	read       []dctl.Message
	readLimit  int
	readErr    error
	unreacted  []outReact
	reactErr   error
	unreactErr error

	threads      []outMsg
	members      []outMsg
	public       []outMsg
	threadErr    error
	publicErr    error
	memberErr    error
	nextThreadID string
	started      int

	got    []outMsg
	getMsg *dctl.Message
	getErr error

	edited          []outEdit
	deleted         []string
	deletedChannels []string
	deleteChanErr   error

	trace      []string
	fileSends  int
	filesErr   error
	filesErrAt int

	threadList    []dctl.Channel
	threadListErr error
	listed        []string
	threadOpErr   error
	archived      []string
	unarchived    []string

	pinnedList []dctl.Message
	pinsOf     []string
	pinnedErr  error
	pinned     []outPin
	unpinned   []outPin
	pinErr     error
}

func (f *fakeClient) Send(_ context.Context, ch, content string) (*dctl.Message, error) {
	f.sends++
	if f.sendErr != nil && (f.sendErrAt == 0 || f.sendErrAt == f.sends) {
		return nil, f.sendErr
	}
	f.sent = append(f.sent, outMsg{ch, content})
	f.trace = append(f.trace, fmt.Sprintf("send %s %q", ch, content))
	return &dctl.Message{ID: "m1"}, nil
}

func (f *fakeClient) SendOperatorOnly(ctx context.Context, ch, content string) (*dctl.Message, error) {
	return f.Send(ctx, ch, operatorOnlyMark+content)
}

func (f *fakeClient) Reply(_ context.Context, ch, to, content string) (*dctl.Message, error) {
	f.replied = append(f.replied, outReply{ch, to, content})
	f.trace = append(f.trace, fmt.Sprintf("reply %s %s %q", ch, to, content))
	return &dctl.Message{ID: "m2"}, nil
}

func (f *fakeClient) SendFiles(_ context.Context, ch, content string, files []dctl.File) (*dctl.Message, error) {
	return f.sendFiles(ch, "", content, files)
}

func (f *fakeClient) ReplyFiles(_ context.Context, ch, to, content string, files []dctl.File) (*dctl.Message, error) {
	return f.sendFiles(ch, to, content, files)
}

func (f *fakeClient) sendFiles(ch, to, content string, files []dctl.File) (*dctl.Message, error) {
	f.fileSends++
	if f.filesErr != nil && (f.filesErrAt == 0 || f.filesErrAt == f.fileSends) {
		return nil, f.filesErr
	}
	line, err := describeFileSend(ch, to, content, files)
	if err != nil {
		return nil, err
	}
	f.trace = append(f.trace, line)
	return &dctl.Message{ID: fmt.Sprintf("f%d", f.fileSends)}, nil
}

func describeFileSend(ch, to, content string, files []dctl.File) (string, error) {
	named := make([]string, 0, len(files))
	for _, file := range files {
		body, err := io.ReadAll(file.Content)
		if err != nil {
			return "", err
		}
		named = append(named, file.Name+"="+string(body))
	}
	if to == "" {
		return fmt.Sprintf("send-files %s %q [%s]", ch, content, strings.Join(named, " ")), nil
	}
	return fmt.Sprintf("reply-files %s %s %q [%s]", ch, to, content, strings.Join(named, " ")), nil
}

func (f *fakeClient) React(_ context.Context, ch, msg, emoji string) error {
	if f.reactErr != nil {
		return f.reactErr
	}
	f.reacted = append(f.reacted, outReact{ch, msg, emoji})
	return nil
}

func (f *fakeClient) SendSelectMenu(_ context.Context, ch, _, content, customID string, _ []dctl.SelectOption) (*dctl.Message, error) {
	if f.menuErr != nil {
		return nil, f.menuErr
	}
	f.menus = append(f.menus, outMenu{ch, content, customID})
	return &dctl.Message{ID: "m3"}, nil
}

func (f *fakeClient) ReadMessages(_ context.Context, _ string, limit int, _ string) ([]dctl.Message, error) {
	f.readLimit = limit
	if f.readErr != nil {
		return nil, f.readErr
	}
	return f.read, nil
}

func (f *fakeClient) Unreact(_ context.Context, ch, msg, emoji string) error {
	if f.unreactErr != nil {
		return f.unreactErr
	}
	f.unreacted = append(f.unreacted, outReact{ch, msg, emoji})
	return nil
}

func (f *fakeClient) GetMessage(_ context.Context, ch, id string) (*dctl.Message, error) {
	f.got = append(f.got, outMsg{ch, id})
	if f.getErr != nil {
		return nil, f.getErr
	}
	return f.getMsg, nil
}

func (f *fakeClient) CreatePrivateThread(_ context.Context, ch, name string) (string, error) {
	if f.threadErr != nil {
		return "", f.threadErr
	}
	f.threads = append(f.threads, outMsg{ch, name})
	if f.nextThreadID == "" {
		return "thread1", nil
	}
	return f.nextThreadID, nil
}

func (f *fakeClient) StartThread(_ context.Context, ch, msg, name string) (string, error) {
	if f.publicErr != nil {
		return "", f.publicErr
	}
	f.public = append(f.public, outMsg{msg, name})
	f.started++
	return fmt.Sprintf("%s-t%d", ch, f.started), nil
}

func (f *fakeClient) AddThreadMember(_ context.Context, thread, user string) error {
	if f.memberErr != nil {
		return f.memberErr
	}
	f.members = append(f.members, outMsg{thread, user})
	return nil
}

func (f *fakeClient) EditMessage(_ context.Context, ch, id, content string) (*dctl.Message, error) {
	f.edited = append(f.edited, outEdit{ch, id, content})
	return &dctl.Message{ID: id}, nil
}

func (f *fakeClient) DeleteMessage(_ context.Context, ch, id string) error {
	f.deleted = append(f.deleted, ch+"/"+id)
	return nil
}

func (f *fakeClient) DeleteChannel(_ context.Context, id string) error {
	f.deletedChannels = append(f.deletedChannels, id)
	return f.deleteChanErr
}

func (f *fakeClient) ActiveThreads(_ context.Context, channelID string) ([]dctl.Channel, error) {
	f.listed = append(f.listed, channelID)
	return f.threadList, f.threadListErr
}

func (f *fakeClient) ArchiveThread(_ context.Context, threadID string) error {
	f.archived = append(f.archived, threadID)
	return f.threadOpErr
}

func (f *fakeClient) UnarchiveThread(_ context.Context, threadID string) error {
	f.unarchived = append(f.unarchived, threadID)
	return f.threadOpErr
}

func (f *fakeClient) PinnedMessages(_ context.Context, channelID string) ([]dctl.Message, error) {
	f.pinsOf = append(f.pinsOf, channelID)
	return f.pinnedList, f.pinnedErr
}

func (f *fakeClient) PinMessage(_ context.Context, channelID, messageID string) error {
	f.pinned = append(f.pinned, outPin{channelID, messageID})
	return f.pinErr
}

func (f *fakeClient) UnpinMessage(_ context.Context, channelID, messageID string) error {
	f.unpinned = append(f.unpinned, outPin{channelID, messageID})
	return f.pinErr
}

var _ gateway.Gateway = (*Gateway)(nil)

func TestGatewayManifest(t *testing.T) {
	g := NewGateway(&fakeClient{}, testRun(), testMessages(), testLog())
	m := g.Manifest()
	if m.Kind != "discord" || m.Category != contracts.CategoryGateway {
		t.Fatalf("bad manifest %+v", m)
	}
	if !m.Capabilities.Reactions || !m.Capabilities.SelectMenus || !m.Capabilities.Replies {
		t.Fatalf("discord should announce all capabilities: %+v", m.Capabilities)
	}
	hosts := make(map[string]bool)
	for _, h := range m.AttachmentHosts {
		hosts[h] = true
	}
	if !hosts["cdn.discordapp.com"] || !hosts["media.discordapp.net"] {
		t.Fatalf("manifest attachment hosts = %v, want the Discord CDN", m.AttachmentHosts)
	}
}

func TestGatewayTranslatesActions(t *testing.T) {
	fc := &fakeClient{}
	g := NewGateway(fc, testRun(), testMessages(), testLog())
	ctx := context.Background()
	conv := contracts.Conversation{Gateway: "discord", ID: "chan"}

	_, err := g.Post(ctx, conv, "hello")
	requireNoError(t, err)
	_, err = g.Reply(ctx, conv, "mid", "answer")
	requireNoError(t, err)
	requireNoError(t, g.React(ctx, conv, "mid", "👀"))
	requireNoError(t, g.Menu(ctx, conv, "mid", "pick", []contracts.Choice{{Label: "A", Value: "a"}}))

	if len(fc.sent) != 1 || len(fc.replied) != 1 || len(fc.reacted) != 1 || len(fc.menus) != 1 {
		t.Fatalf("translation incomplete: %+v", fc)
	}
}

func TestGatewayEditsAndDeletes(t *testing.T) {
	var _ gateway.MessageEditor = (*Gateway)(nil)

	f := &fakeClient{}
	g := NewGateway(f, testRun(), testMessages(), testLog())
	if err := g.Edit(context.Background(), "c1", "m1", "fixed"); err != nil {
		t.Fatalf("edit: %v", err)
	}
	if len(f.edited) != 1 || f.edited[0] != (outEdit{"c1", "m1", "fixed"}) {
		t.Fatalf("edit must reach the client unchanged: %v", f.edited)
	}
	if err := g.Delete(context.Background(), "c1", "m1"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if len(f.deleted) != 1 || f.deleted[0] != "c1/m1" {
		t.Fatalf("delete must reach the client unchanged: %v", f.deleted)
	}
}

func TestGatewayEmitToForwardsToTheConversationSink(t *testing.T) {
	f := &fakeRender{}
	g := NewGateway(&fakeClient{}, testRun(), testMessages(), testLog())
	g.sinks = newSinks(testWiring(f), staticLevels(levelFull))
	conv := contracts.Conversation{ID: "c1"}
	g.EmitTo(conv, contracts.Event{Body: contracts.HumanEvent{}})
	g.EmitTo(conv, contracts.Event{Body: contracts.ReplyEvent{Text: "ok"}})
	if got := f.postsTo("c1"); len(got) != 1 || got[0] != "ok" {
		t.Fatalf("posts = %v, want [ok]", got)
	}
}

func TestProjectEventEmittedThroughEmitToRemembersTheProjectAndArmsThePlaybook(t *testing.T) {
	cases := map[string]bool{"no turn is open": false, "a turn is open": true}
	for name, midTurn := range cases {
		t.Run(name, func(t *testing.T) {
			pick := newProjectPickThroughEmitTo(t, midTurn)
			pick.assertSilentEvent(t)
			pick.assertRemembered(t)
			pick.assertSingleNotice(t)
			pick.assertPlaybookArmed(t)
		})
	}
}

type projectPickThroughEmitTo struct {
	r       *router
	ctrl    *fakeCtrl
	c       *fakeClient
	f       *fakeRender
	g       *Gateway
	session string
	notice  contracts.Notice
	conv    contracts.Conversation
	sent    int
}

func newProjectPickThroughEmitTo(t *testing.T, midTurn bool) *projectPickThroughEmitTo {
	t.Helper()
	r, ctrl, c, f := newTestRouterRendering(t)
	g := NewGateway(c, testRun(), testMessages(), testLog())
	g.sinks = r.sinks
	conv := contracts.Conversation{Gateway: gatewayKind, ID: "c1"}
	r.onMessage(context.Background(), ownerPing("fix the login bug"))
	session := ctrl.created[0].Name
	registerIncarnation(ctrl, session, "c1", "inc-c1")
	if midTurn {
		g.EmitTo(conv, contracts.Event{Agent: "claude", TurnID: "turn-1", SessionIncarnation: "inc-c1", Body: contracts.HumanEvent{Who: "leo", Text: "fix the login bug"}})
	}
	notice := contracts.Notice{Code: contracts.CodeSessionProjectSet, Args: []contracts.Arg{contracts.Text("Name", session), contracts.Text("Project", "herrscher")}}
	pick := &projectPickThroughEmitTo{r: r, ctrl: ctrl, c: c, f: f, g: g, session: session, notice: notice, conv: conv}
	pick.sent = len(c.sent)
	g.EmitTo(conv, contracts.Event{SessionIncarnation: "inc-c1", TurnID: "turn-1", Agent: "claude", Body: contracts.ProjectEvent{Project: "herrscher", Notice: &notice}})
	return pick
}

func (p *projectPickThroughEmitTo) assertSilentEvent(t *testing.T) {
	t.Helper()
	if len(p.f.posts) != 0 || len(p.c.sent) != p.sent {
		t.Fatalf("the project event posted on its own: posts=%q sent=%d, want the host's notice to be the only message", p.f.posts, len(p.c.sent)-p.sent)
	}
}

func (p *projectPickThroughEmitTo) assertRemembered(t *testing.T) {
	t.Helper()
	if got := p.r.binds.Repo("c1"); got != projectValue("herrscher") {
		t.Fatalf("Repo(c1) = %q, want the project remembered through EmitTo", got)
	}
}

func (p *projectPickThroughEmitTo) assertSingleNotice(t *testing.T) {
	t.Helper()
	if _, err := p.g.Notify(context.Background(), p.conv, i18n.English, p.notice); err != nil {
		t.Fatalf("Notify: %v", err)
	}
	if got := len(p.c.sent) - p.sent; got != 1 {
		t.Fatalf("messages for the project pick = %d, want exactly one", got)
	}
}

func (p *projectPickThroughEmitTo) assertPlaybookArmed(t *testing.T) {
	t.Helper()
	second := ownerPing("now the tests")
	second.ID = "m2"
	p.r.onMessage(context.Background(), second)
	if got := p.ctrl.submitted[p.session][1].Context.Playbook; got != "pr-job" {
		t.Fatalf("turn after the pick playbook = %q, want the playbook armed through EmitTo", got)
	}
}
