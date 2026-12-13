package discord

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Herrscherd/dctl"
	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestRouteSubcommand(t *testing.T) {
	d := dctl.InteractionData{
		Name: "set",
		Options: []dctl.InteractionOption{{
			Name: "home", Type: 1,
			Options: []dctl.InteractionOption{{Name: "channel", Type: 7, Value: "cat1"}},
		}},
	}
	path, leaves := route(d)
	if !slices.Equal(path, []string{"set", "home"}) {
		t.Fatalf("path = %v", path)
	}
	if len(leaves) != 1 || leaves[0].Name != "channel" {
		t.Fatalf("leaves = %+v", leaves)
	}
}

func TestRouteGroup(t *testing.T) {
	d := dctl.InteractionData{
		Name: "grouped",
		Options: []dctl.InteractionOption{{
			Name: "inner", Type: 2,
			Options: []dctl.InteractionOption{{
				Name: "add", Type: 1,
				Options: []dctl.InteractionOption{
					{Name: "name", Type: 3, Value: "demo"},
					{Name: "user", Type: 6, Value: "u1"},
				},
			}},
		}},
	}
	path, leaves := route(d)
	if !slices.Equal(path, []string{"grouped", "inner", "add"}) {
		t.Fatalf("path = %v", path)
	}
	if len(leaves) != 2 {
		t.Fatalf("leaves = %+v", leaves)
	}
}

func TestFlagsFromKeepsDashLedTextOutOfTheNextFlag(t *testing.T) {
	for _, name := range []string{"account", "effort", "host", "model", "name", "project", "clone"} {
		for _, value := range []string{"--shared", "-x", "--"} {
			got := flagsFrom([]dctl.InteractionOption{{Name: name, Type: 3, Value: value}})
			if want := []string{"--" + name + "=" + value}; !slices.Equal(got, want) {
				t.Fatalf("flagsFrom(%s=%q) = %v, want %v", name, value, got, want)
			}
		}
	}
}

func TestFlagsFrom(t *testing.T) {
	leaves := []dctl.InteractionOption{
		{Name: "name", Type: 3, Value: "demo"},
		{Name: "shared", Type: 5, Value: true},
		{Name: "force", Type: 5, Value: false},
		{Name: "backend", Type: 3, Value: "oneshot"},
	}
	got := flagsFrom(leaves)
	want := []string{"--name", "demo", "--shared", "--backend", "oneshot"}
	if !slices.Equal(got, want) {
		t.Fatalf("flagsFrom = %v, want %v", got, want)
	}
}

func TestValStr(t *testing.T) {
	if valStr("x") != "x" || valStr(true) != "true" || valStr(float64(42)) != "42" {
		t.Fatalf("valStr mismatch")
	}
}

func TestListUsers(t *testing.T) {
	if got := listUsers(testMessages(), "allowlist", nil); got != "allowlist: empty (everyone is allowed)" {
		t.Fatalf("empty list = %q", got)
	}
	if got := listUsers(testMessages(), "allowlist", []string{"a", "b"}); got != "allowlist: <@a>, <@b>" {
		t.Fatalf("list = %q", got)
	}
}

func testAllowStore(t *testing.T) *allowStore {
	t.Helper()
	return newAllowStore(filepath.Join(t.TempDir(), "allow.json"), testLog())
}

type fakeAcker struct{ acked []string }

func (f *fakeAcker) Ack(_ context.Context, _, _, content string) error {
	f.acked = append(f.acked, content)
	return nil
}

func TestComponentInteractionRoutesToPickNotTheRegistry(t *testing.T) {
	r, ctrl, _ := newTestRouter(t)
	ctrl.live["ch-c1"] = true
	ack := &fakeAcker{}
	s := &slash{log: testLog(), msgs: testMessages(), router: r, comp: ack, allow: testAllowStore(t)}

	s.onInteraction(context.Background(), dctl.Interaction{
		Type:      dctl.InteractionComponent,
		ChannelID: "c1",
		Data:      dctl.InteractionData{CustomID: ChoiceCustomID("ch-c1"), Values: []string{"yes"}},
	})

	if got := ctrl.picked["ch-c1"]; len(got) != 1 || got[0] != "yes" {
		t.Fatalf("picked = %v, want [yes]", got)
	}
	if len(ack.acked) != 1 {
		t.Fatalf("acked = %v, want the click acknowledged so the dropdown collapses", ack.acked)
	}
}

func TestBindComponentInteractionCreatesTheSession(t *testing.T) {
	r, ctrl, _ := newTestRouter(t)
	ctrl.repos = []contracts.RepoRef{{Name: "herrscher", Local: true}}
	r.onMessage(context.Background(), ownerPing("fix it"))
	s := &slash{log: testLog(), msgs: testMessages(), router: r, comp: &fakeAcker{}, allow: testAllowStore(t)}

	s.onInteraction(context.Background(), dctl.Interaction{
		Type:      dctl.InteractionComponent,
		ChannelID: "c1",
		Data:      dctl.InteractionData{CustomID: BindCustomID("c1"), Values: []string{"local:herrscher"}},
	})

	if len(ctrl.created) != 1 {
		t.Fatalf("created = %+v, want the session created from the click", ctrl.created)
	}
}

func TestUnknownComponentIsDropped(t *testing.T) {
	r, _, _ := newTestRouter(t)
	ack := &fakeAcker{}
	s := &slash{log: testLog(), msgs: testMessages(), router: r, comp: ack, allow: testAllowStore(t)}
	s.onInteraction(context.Background(), dctl.Interaction{
		Type: dctl.InteractionComponent,
		Data: dctl.InteractionData{CustomID: "someone-elses-menu", Values: []string{"x"}},
	})
	if len(ack.acked) != 0 {
		t.Fatalf("acked = %v, want nothing", ack.acked)
	}
}

func TestAllowGateReadsTheCallerInDMsToo(t *testing.T) {
	allow := newAllowStore(filepath.Join(t.TempDir(), "allow.json"), testLog())
	if err := allow.AddGlobal("owner1"); err != nil {
		t.Fatal(err)
	}
	s := &slash{log: testLog(), msgs: testMessages(), allow: allow}
	if !s.gate(context.Background(), dctl.Interaction{User: dctl.Author{ID: "owner1"}}) {
		t.Fatal("the owner was denied in a DM")
	}
	if !s.gate(context.Background(), dctl.Interaction{Member: dctl.Member{User: dctl.Author{ID: "owner1"}}}) {
		t.Fatal("the owner was denied in a guild")
	}
}

func TestStopInterruptsTheSessionThisConversationIsBoundTo(t *testing.T) {
	r, ctrl, _ := newTestRouter(t)
	if err := r.binds.Bind("c1", "ch-c1"); err != nil {
		t.Fatal(err)
	}
	ctrl.live["ch-c1"] = true
	s := &slash{log: testLog(), msgs: testMessages(), router: r, ctrl: ctrl}

	if got := s.stop(testMessages(), "c1", "", true); !strings.Contains(got, "interrupted") {
		t.Fatalf("stop = %q, want the turn reported as interrupted", got)
	}
	if !slices.Equal(ctrl.interrupted, []string{"ch-c1"}) {
		t.Fatalf("interrupted = %v, want [ch-c1]", ctrl.interrupted)
	}
}

func TestStopReportsWhenNothingIsRunning(t *testing.T) {
	r, ctrl, _ := newTestRouter(t)
	s := &slash{log: testLog(), msgs: testMessages(), router: r, ctrl: ctrl}
	if got := s.stop(testMessages(), "c1", "", true); !strings.Contains(got, "no turn is running") {
		t.Fatalf("stop = %q, want it to report no live turn", got)
	}
}

func TestVerbosityRetunesOneConversationOnly(t *testing.T) {
	binds := newBindStore(filepath.Join(t.TempDir(), "router.json"), testLog())
	s := &slash{log: testLog(), msgs: testMessages(), binds: binds}

	if got := s.setVerbosity(testMessages(), "c1", levelFull); !strings.Contains(got, levelFull) {
		t.Fatalf("setVerbosity = %q, want the new level confirmed", got)
	}
	if got := binds.Level("c1"); got != levelFull {
		t.Fatalf("level(c1) = %q, want %q", got, levelFull)
	}
	if got := binds.Level("c2"); got != "" {
		t.Fatalf("level(c2) = %q, retuning one room changed another", got)
	}
}

func TestVerbosityRefusesAnUnknownLevel(t *testing.T) {
	binds := newBindStore(filepath.Join(t.TempDir(), "router.json"), testLog())
	s := &slash{log: testLog(), msgs: testMessages(), binds: binds}

	if got := s.setVerbosity(testMessages(), "c1", "loud"); !strings.Contains(got, "unknown") {
		t.Fatalf("setVerbosity = %q, want it refused", got)
	}
	if got := binds.Level("c1"); got != "" {
		t.Fatalf("level(c1) = %q, want nothing stored", got)
	}
}

func TestReadIsSuppressedForPushDrivenChannels(t *testing.T) {
	binds := newBindStore(filepath.Join(t.TempDir(), "router.json"), testLog())
	if err := binds.Bind("c1", "ch-c1"); err != nil {
		t.Fatal(err)
	}
	p := &Platform{binds: binds, bots: newVoiceBots(clientOn(roundTripFunc(func(*http.Request) (*http.Response, error) {
		t.Error("Read hit the network for a push-driven channel")
		return nil, errors.New("offline")
	})))}
	got, err := p.Read(context.Background(), "c1", 100, "")
	if err != nil || len(got) != 0 {
		t.Fatalf("Read = %v, %v; want empty and no error", got, err)
	}
}

func TestSupportModeUnbindsTheChannel(t *testing.T) {
	binds := newBindStore(filepath.Join(t.TempDir(), "router.json"), testLog())
	s := &slash{log: testLog(), msgs: testMessages(), binds: binds}
	if err := binds.Bind("c1", "ch-c1"); err != nil {
		t.Fatal(err)
	}

	if got := s.setMode(testMessages(), "c1", supportMode); !strings.Contains(got, "support") {
		t.Fatalf("setMode = %q, want the mode confirmed", got)
	}
	if got := binds.Mode("c1"); got != supportMode {
		t.Fatalf("mode(c1) = %q, want %q", got, supportMode)
	}
	if got := binds.Session("c1"); got != "" {
		t.Fatalf("session(c1) = %q, want the old binding dropped", got)
	}
	if got := binds.Mode("c2"); got != "" {
		t.Fatalf("mode(c2) = %q, one room's mode changed another", got)
	}
}

func TestNormalModeTakesTheChannelBackOut(t *testing.T) {
	binds := newBindStore(filepath.Join(t.TempDir(), "router.json"), testLog())
	s := &slash{log: testLog(), msgs: testMessages(), binds: binds}
	if got := s.setMode(testMessages(), "c1", supportMode); got == "" {
		t.Fatal("setMode said nothing")
	}

	if got := s.setMode(testMessages(), "c1", normalMode); !strings.Contains(got, "normal") {
		t.Fatalf("setMode = %q, want the mode confirmed", got)
	}
	if got := binds.Mode("c1"); got != "" {
		t.Fatalf("mode(c1) = %q, want nothing stored", got)
	}
}

func TestAnUnknownModeIsRefused(t *testing.T) {
	binds := newBindStore(filepath.Join(t.TempDir(), "router.json"), testLog())
	s := &slash{log: testLog(), msgs: testMessages(), binds: binds}

	if got := s.setMode(testMessages(), "c1", "helpdesk"); !strings.Contains(got, "unknown") {
		t.Fatalf("setMode = %q, want it refused", got)
	}
	if got := binds.Mode("c1"); got != "" {
		t.Fatalf("mode(c1) = %q, want nothing stored", got)
	}
}

func TestASyncThatIsRateLimitedIsRetried(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		backoff := []time.Duration{time.Minute, time.Minute, time.Minute}
		calls := 0
		start := time.Now()
		syncWithRetry(context.Background(), func(context.Context) error {
			calls++
			if calls < 3 {
				return errors.New("429: You are being rate limited")
			}
			return nil
		}, testLog(), backoff)

		if calls != 3 {
			t.Fatalf("calls = %d, want the sync retried until it landed", calls)
		}
		if waited := time.Since(start); waited != 2*time.Minute {
			t.Fatalf("waited %v between attempts, want the two backoffs of a minute", waited)
		}
	})
}

func TestASyncThatKeepsFailingGivesUp(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		backoff := []time.Duration{time.Minute}
		calls := 0
		start := time.Now()
		syncWithRetry(context.Background(), func(context.Context) error {
			calls++
			return errors.New("nope")
		}, testLog(), backoff)

		if calls != 2 {
			t.Fatalf("calls = %d, want one retry then a report", calls)
		}
		if waited := time.Since(start); waited != time.Minute {
			t.Fatalf("waited %v, want the single backoff of a minute", waited)
		}
	})
}

func TestASyncStopsWhenTheDaemonDoes(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		calls := 0
		syncWithRetry(ctx, func(context.Context) error {
			calls++
			cancel()
			return errors.New("429")
		}, testLog(), []time.Duration{time.Hour})

		if calls != 1 {
			t.Fatalf("calls = %d, want no retry once the daemon is gone", calls)
		}
	})
}

func TestComponentClicksAreGatedByTheAllowList(t *testing.T) {
	cases := []struct {
		name    string
		allowed string
		caller  string
		want    bool
	}{
		{"allowed caller answers the menu", "u1", "u1", true},
		{"stranger is refused", "u1", "u2", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r, ctrl, _ := newTestRouter(t)
			ctrl.live["ch-c1"] = true
			allow := testAllowStore(t)
			if err := allow.AddGlobal(tc.allowed); err != nil {
				t.Fatal(err)
			}
			ack := &fakeAcker{}
			s := &slash{log: testLog(), msgs: testMessages(), router: r, comp: ack, allow: allow}

			s.onInteraction(context.Background(), dctl.Interaction{
				Type:      dctl.InteractionComponent,
				ChannelID: "c1",
				Member:    dctl.Member{User: dctl.Author{ID: tc.caller}},
				Data:      dctl.InteractionData{CustomID: ChoiceCustomID("ch-c1"), Values: []string{"yes"}},
			})

			if got := len(ctrl.picked["ch-c1"]) == 1; got != tc.want {
				t.Fatalf("picked = %v, want answered = %v", ctrl.picked, tc.want)
			}
			if len(ack.acked) != 1 {
				t.Fatalf("acked = %v, want the click acknowledged", ack.acked)
			}
		})
	}
}

func TestSaveNoteSaysAnUnreadableFileRefusesChanges(t *testing.T) {
	s := &slash{log: testLog(), msgs: testMessages()}
	got := s.saveNote(testMessages(), fmt.Errorf("%w: corrupt", errStoreLocked), "allow", "ok")
	if !strings.Contains(got, "unreadable") || strings.Contains(got, "next restart") {
		t.Fatalf("saveNote = %q, want the unreadable-file refusal", got)
	}
}

func TestSaveNoteSaysAFailedWriteIsLost(t *testing.T) {
	s := &slash{log: testLog(), msgs: testMessages()}
	got := s.saveNote(testMessages(), errors.New("disk full"), "allow", "ok")
	if !strings.Contains(got, "lost at the next restart") || strings.Contains(got, "unreadable") {
		t.Fatalf("saveNote = %q, want the lost-on-restart warning", got)
	}
}

func TestRunShowsWhatTheDispatchReturned(t *testing.T) {
	r, ctrl, _ := newTestRouter(t)
	s := &slash{log: testLog(), msgs: testMessages(), router: r, ctrl: ctrl}
	tests := []struct {
		name   string
		result contracts.Result
		want   string
	}{
		{"data is the reply", contracts.DataResult("the reply"), "the reply"},
		{"nil data is done", contracts.DataResult(nil), "done"},
		{"empty data is done", contracts.DataResult(""), "done"},
		{"a notice is rendered", contracts.NoticeResult(contracts.Notice{
			Code: contracts.CodeSessionClosed, Args: []contracts.Arg{contracts.Text("Name", "alpha")},
		}), "session alpha closed"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ctrl.dispatched = tc.result
			if got := s.run(context.Background(), testMessages(), []string{"x"}); got != tc.want {
				t.Fatalf("run = %q, want %q", got, tc.want)
			}
		})
	}
}
