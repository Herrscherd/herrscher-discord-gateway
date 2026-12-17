package discord

import (
	"bytes"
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
	"github.com/Herrscherd/herrscher-contracts/i18n"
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

func TestRetiredProjectButtonGetsAnAnswer(t *testing.T) {
	r, _, _ := newTestRouter(t)
	ack := &fakeAcker{}
	s := &slash{log: testLog(), msgs: testMessages(), router: r, comp: ack, allow: testAllowStore(t)}

	s.onInteraction(context.Background(), dctl.Interaction{
		Type:      dctl.InteractionComponent,
		ChannelID: "c1",
		Data:      dctl.InteractionData{CustomID: "dctlbind:c1", Values: []string{"herrscher"}},
	})

	want := testMessages().say("discord.bind.menu_retired", nil)
	if len(ack.acked) != 1 || ack.acked[0] != want {
		t.Fatalf("acked = %v, want the retired-menu answer %q", ack.acked, want)
	}
	if want == "discord.bind.menu_retired" {
		t.Fatalf("the answer is the raw key, the catalog does not hold it")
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
	allow := &allowStore{Global: []string{"owner1"}}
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
			allow := &allowStore{Global: []string{tc.allowed}}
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

func TestARunFailureWithoutANoticeShowsALocalisedMessageNotTheHostText(t *testing.T) {
	const hostText = "session.refused: the host refused this command in english"
	r, ctrl, _ := newTestRouter(t)
	s := &slash{log: testLog(), msgs: testMessages(), router: r, ctrl: ctrl}
	ctrl.dispatchErr = errors.New(hostText)
	for _, lang := range []i18n.Language{i18n.English, i18n.French} {
		t.Run(lang.String(), func(t *testing.T) {
			texts := testMessages().in(lang)
			got := s.run(context.Background(), texts, []string{"x"})
			if strings.Contains(got, hostText) || strings.Contains(got, "refused") {
				t.Fatalf("run = %q, want no host text", got)
			}
			if want := texts.say("discord.run.failed", nil); got != want {
				t.Fatalf("run = %q, want %q", got, want)
			}
		})
	}
}

func TestARunResultWithAnUnexpectedNoticeShowsTheLocalisedMessageNotTheHostText(t *testing.T) {
	const hostText = "session.refused: the host refused this command in english"
	r, ctrl, _ := newTestRouter(t)
	s := &slash{log: testLog(), msgs: testMessages(), router: r, ctrl: ctrl}
	ctrl.dispatched = contracts.NoticeResult(contracts.Notice{
		Code: contracts.CodeUnexpected, Args: []contracts.Arg{contracts.Text("Detail", hostText)},
	})
	for _, lang := range []i18n.Language{i18n.English, i18n.French} {
		t.Run(lang.String(), func(t *testing.T) {
			texts := testMessages().in(lang)
			got := s.run(context.Background(), texts, []string{"x"})
			if strings.Contains(got, hostText) {
				t.Fatalf("run = %q, want no host text", got)
			}
			if want := texts.say("discord.run.failed", nil); got != want {
				t.Fatalf("run = %q, want %q", got, want)
			}
		})
	}
}

func TestARunFailureJournalsTheErrorTypeNotItsText(t *testing.T) {
	const identifier = "123456789012345678"
	r, ctrl, _ := newTestRouter(t)
	var logs bytes.Buffer
	msgs := testMessages()
	msgs.log = bufferLog(&logs)
	s := &slash{log: testLog(), msgs: msgs, router: r, ctrl: ctrl}
	ctrl.dispatchErr = errors.New("session.refused: member " + identifier + " is not allowed")
	s.run(context.Background(), msgs, []string{"x"})
	if strings.Contains(logs.String(), identifier) {
		t.Fatalf("journal = %q, want no identifier from the error text", logs.String())
	}
	if !strings.Contains(logs.String(), "*errors.errorString") {
		t.Fatalf("journal = %q, want the error type", logs.String())
	}
}

func TestARunFailureWithANoticeKeepsItsReason(t *testing.T) {
	r, ctrl, _ := newTestRouter(t)
	s := &slash{log: testLog(), msgs: testMessages(), router: r, ctrl: ctrl}
	ctrl.dispatchErr = contracts.AccessRefused("probe reason")
	if got := s.run(context.Background(), testMessages(), []string{"x"}); !strings.Contains(got, "probe reason") {
		t.Fatalf("run = %q, want the typed reason", got)
	}
}

func TestArgsOfMapsEverySessionCreateSpelling(t *testing.T) {
	project := dctl.InteractionOption{Name: "project", Type: 3, Value: "herrscher"}
	cases := []struct {
		name string
		data dctl.InteractionData
		want []string
	}{
		{
			name: "new is the host's create",
			data: dctl.InteractionData{Name: "session", Options: []dctl.InteractionOption{{
				Name: "new", Type: 1, Options: []dctl.InteractionOption{project},
			}}},
			want: []string{"session", "create", "--project", "herrscher"},
		},
		{
			name: "create is passed through",
			data: dctl.InteractionData{Name: "session", Options: []dctl.InteractionOption{{
				Name: "create", Type: 1, Options: []dctl.InteractionOption{project},
			}}},
			want: []string{"session", "create", "--project", "herrscher"},
		},
		{
			name: "role map add keeps its group",
			data: dctl.InteractionData{Name: "role", Options: []dctl.InteractionOption{{
				Name: "map", Type: 2, Options: []dctl.InteractionOption{{
					Name: "add", Type: 1, Options: []dctl.InteractionOption{
						{Name: "group", Type: 3, Value: "g1"},
						{Name: "role", Type: 3, Value: "admin"},
					},
				}},
			}}},
			want: []string{"role", "map", "add", "--group", "g1", "--role", "admin"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := argsOf(tc.data); !slices.Equal(got, tc.want) {
				t.Fatalf("argsOf = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestARunFailureWithAnUnexpectedNoticeErrorShowsTheLocalisedMessage(t *testing.T) {
	const hostText = "session.refused: the host refused this command in english"
	r, ctrl, _ := newTestRouter(t)
	s := &slash{log: testLog(), msgs: testMessages(), router: r, ctrl: ctrl}
	ctrl.dispatchErr = refusedSendError{notice: contracts.Notice{
		Code: contracts.CodeUnexpected, Args: []contracts.Arg{contracts.Text("Detail", hostText)},
	}}
	for _, lang := range []i18n.Language{i18n.English, i18n.French} {
		t.Run(lang.String(), func(t *testing.T) {
			texts := testMessages().in(lang)
			got := s.run(context.Background(), texts, []string{"x"})
			if strings.Contains(got, hostText) {
				t.Fatalf("run = %q, want no host text", got)
			}
			if want := texts.say("discord.run.failed", nil); got != want {
				t.Fatalf("run = %q, want %q", got, want)
			}
		})
	}
}

func TestAnUnknownCommandJournalsItsTypeNotItsText(t *testing.T) {
	const name = "ghostcmdzeta"
	var logs bytes.Buffer
	s := &slash{log: bufferLog(&logs), reg: &dctl.Registry{}, msgs: testMessages(), allow: testAllowStore(t)}
	s.onInteraction(context.Background(), dctl.Interaction{
		Type: dctl.InteractionCommand,
		Data: dctl.InteractionData{Name: name},
	})
	out := logs.String()
	if !strings.Contains(out, "dispatch interaction failed") || !strings.Contains(out, "err.types=") {
		t.Fatalf("journal = %q, want the failed dispatch with its error types", out)
	}
	if strings.Contains(out, name) {
		t.Fatalf("journal = %q, want no command name or error text", out)
	}
}
