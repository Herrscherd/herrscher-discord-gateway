package discord

import (
	"context"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"
	"unicode/utf8"

	"github.com/Herrscherd/dctl"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
)

type dispatchRecorder struct {
	gateway.SessionControl

	args       [][]string
	principals []string
	result     contracts.Result
	err        error
	sessions   []contracts.SessionInfo
}

func (d *dispatchRecorder) Dispatch(ctx context.Context, args []string) (contracts.Result, error) {
	d.args = append(d.args, args)
	d.principals = append(d.principals, contracts.PrincipalFrom(ctx))
	return d.result, d.err
}

func (d *dispatchRecorder) Sessions() []contracts.SessionInfo { return d.sessions }

func createInteraction(options ...dctl.InteractionOption) dctl.Interaction {
	return dctl.Interaction{Data: dctl.InteractionData{
		Name: "session",
		Options: []dctl.InteractionOption{{
			Name: "create", Type: optSubCommand, Options: options,
		}},
	}}
}

func focusedOption(name, text string) dctl.InteractionOption {
	return dctl.InteractionOption{Name: name, Type: 3, Value: text, Focused: true}
}

func autocompleteOf(t *testing.T, ctrl *dispatchRecorder, ix dctl.Interaction) []dctl.AutocompleteChoice {
	t.Helper()
	s := &slash{log: testLog(), ctrl: ctrl}
	choices, err := s.autoSession(context.Background(), ix)
	if err != nil {
		t.Fatalf("autoSession: %v", err)
	}
	return choices
}

func choiceNames(choices []dctl.AutocompleteChoice) []string {
	names := make([]string, 0, len(choices))
	for _, c := range choices {
		names = append(names, c.Name)
	}
	return names
}

func choiceValues(choices []dctl.AutocompleteChoice) []string {
	values := make([]string, 0, len(choices))
	for _, c := range choices {
		values = append(values, c.Value)
	}
	return values
}

func TestSessionCreateForwardsTheNewOptionsAsFlags(t *testing.T) {
	data := dctl.InteractionData{
		Name: "session",
		Options: []dctl.InteractionOption{{
			Name: "create", Type: optSubCommand,
			Options: []dctl.InteractionOption{
				{Name: "name", Type: 3, Value: "demo"},
				{Name: "host", Type: 3, Value: "build1"},
				{Name: "model", Type: 3, Value: "claude-opus-5-5"},
				{Name: "account", Type: 3, Value: "work"},
				{Name: "effort", Type: 3, Value: "high"},
			},
		}},
	}
	got := argsOf(data)
	want := []string{
		"session", "create",
		"--name", "demo",
		"--host", "build1",
		"--model", "claude-opus-5-5",
		"--account", "work",
		"--effort", "high",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("argsOf = %v, want %v", got, want)
	}
}

func TestSessionCreateAddsNoFlagForAnAbsentOption(t *testing.T) {
	data := dctl.InteractionData{
		Name: "session",
		Options: []dctl.InteractionOption{{
			Name: "create", Type: optSubCommand,
			Options: []dctl.InteractionOption{{Name: "name", Type: 3, Value: "demo"}},
		}},
	}
	got := argsOf(data)
	want := []string{"session", "create", "--name", "demo"}
	if !slices.Equal(got, want) {
		t.Fatalf("argsOf = %v, want %v", got, want)
	}
}

func TestHostAutocompleteProposesWhatTheHostLists(t *testing.T) {
	ctrl := &dispatchRecorder{result: contracts.DataResult(`[{"name":"build1"},{"name":"build2"},{"name":""}]`)}
	choices := autocompleteOf(t, ctrl, createInteraction(focusedOption("host", "")))

	if want := []string{"host", "list", "--json"}; len(ctrl.args) != 1 || !slices.Equal(ctrl.args[0], want) {
		t.Fatalf("dispatched %v, want one call %v", ctrl.args, want)
	}
	if want := []string{"build1", "build2"}; !slices.Equal(choiceNames(choices), want) || !slices.Equal(choiceValues(choices), want) {
		t.Fatalf("host choices = %v, want %v", choiceNames(choices), want)
	}
}

func TestHostAutocompleteFiltersByWhatIsTyped(t *testing.T) {
	ctrl := &dispatchRecorder{result: contracts.DataResult(`[{"name":"build1"},{"name":"Build2"},{"name":"gpu"}]`)}
	choices := autocompleteOf(t, ctrl, createInteraction(focusedOption("host", "BUILD")))
	if want := []string{"build1", "Build2"}; !slices.Equal(choiceNames(choices), want) {
		t.Fatalf("host choices = %v, want %v", choiceNames(choices), want)
	}
}

func TestModelAutocompleteProposesWhatTheModelsListLists(t *testing.T) {
	ctrl := &dispatchRecorder{result: contracts.DataResult(
		`{"models":[{"id":"claude-opus-5-5","label":"Claude Opus 5.5"},{"id":"gpt-x","label":""}]}`,
	)}
	choices := autocompleteOf(t, ctrl, createInteraction(focusedOption("model", "")))

	if want := []string{"models", "list", "--json"}; len(ctrl.args) != 1 || !slices.Equal(ctrl.args[0], want) {
		t.Fatalf("dispatched %v, want one call %v", ctrl.args, want)
	}
	if want := []string{"Claude Opus 5.5", "gpt-x"}; !slices.Equal(choiceNames(choices), want) {
		t.Fatalf("model names = %v, want %v", choiceNames(choices), want)
	}
	if want := []string{"claude-opus-5-5", "gpt-x"}; !slices.Equal(choiceValues(choices), want) {
		t.Fatalf("model values = %v, want %v", choiceValues(choices), want)
	}
}

func TestModelAutocompleteMatchesTheIDOrTheLabel(t *testing.T) {
	result := contracts.DataResult(
		`{"models":[{"id":"claude-opus-5-5","label":"Claude Opus 5.5"},{"id":"claude-haiku-5-5","label":"Claude Haiku 5.5"}]}`,
	)
	tests := []struct {
		typed string
		want  []string
	}{
		{"opus", []string{"claude-opus-5-5"}},
		{"opus 5.5", []string{"claude-opus-5-5"}},
		{"HAIKU", []string{"claude-haiku-5-5"}},
		{"5-5", []string{"claude-opus-5-5", "claude-haiku-5-5"}},
		{"sonnet", nil},
	}
	for _, tc := range tests {
		t.Run(tc.typed, func(t *testing.T) {
			ctrl := &dispatchRecorder{result: result}
			choices := autocompleteOf(t, ctrl, createInteraction(focusedOption("model", tc.typed)))
			if !slices.Equal(choiceValues(choices), tc.want) {
				t.Fatalf("values for %q = %v, want %v", tc.typed, choiceValues(choices), tc.want)
			}
		})
	}
}

func TestHostAndModelAutocompleteProposeNothingWhenTheLookupFails(t *testing.T) {
	tests := []struct {
		name   string
		ctrl   *dispatchRecorder
		option string
	}{
		{"host dispatch error", &dispatchRecorder{err: errors.New("down")}, "host"},
		{"model dispatch error", &dispatchRecorder{err: errors.New("down")}, "model"},
		{"host answers a notice", &dispatchRecorder{result: contracts.NoticeResult(contracts.Notice{Code: contracts.CodeSessionClosed})}, "host"},
		{"model data is not text", &dispatchRecorder{result: contracts.DataResult(42)}, "model"},
		{"host data is not JSON", &dispatchRecorder{result: contracts.DataResult("not json")}, "host"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			choices := autocompleteOf(t, tc.ctrl, createInteraction(focusedOption(tc.option, "")))
			if len(choices) != 0 {
				t.Fatalf("choices = %v, want none", choiceNames(choices))
			}
		})
	}
}

func TestSessionNameAutocompleteStillListsSessions(t *testing.T) {
	ctrl := &dispatchRecorder{sessions: []contracts.SessionInfo{{Name: "alpha"}, {Name: "beta"}}}
	choices := autocompleteOf(t, ctrl, createInteraction(focusedOption("name", "al")))
	if want := []string{"alpha"}; !slices.Equal(choiceNames(choices), want) {
		t.Fatalf("session choices = %v, want %v", choiceNames(choices), want)
	}
	if len(ctrl.args) != 0 {
		t.Fatalf("a session name lookup dispatched %v, want none", ctrl.args)
	}
}

func TestSessionNameAutocompleteLeavesOutNamesOverTheDiscordLimit(t *testing.T) {
	kept := strings.Repeat("s", 100)
	ctrl := &dispatchRecorder{sessions: []contracts.SessionInfo{{Name: strings.Repeat("s", 101)}, {Name: kept}}}
	choices := autocompleteOf(t, ctrl, createInteraction(focusedOption("name", "")))
	if want := []string{kept}; !slices.Equal(choiceValues(choices), want) {
		t.Fatalf("session choices = %v, want only the 100 character name", choiceValues(choices))
	}
}

type blockingControl struct {
	gateway.SessionControl
}

func (blockingControl) Dispatch(ctx context.Context, _ []string) (contracts.Result, error) {
	<-ctx.Done()
	return contracts.Result{}, ctx.Err()
}

func TestAutocompleteLookupGivesUpAfterTheTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := &slash{log: testLog(), ctrl: blockingControl{}}
		lookups := map[string]func() []dctl.AutocompleteChoice{
			"host":  func() []dctl.AutocompleteChoice { return s.autoHosts(context.Background(), "") },
			"model": func() []dctl.AutocompleteChoice { return s.autoModels(context.Background(), "") },
		}
		for name, lookup := range lookups {
			started := time.Now()
			choices := lookup()
			if len(choices) != 0 {
				t.Fatalf("%s choices = %v, want none", name, choiceNames(choices))
			}
			if elapsed := time.Since(started); elapsed > lookupTimeout {
				t.Fatalf("%s lookup took %v, want at most %v", name, elapsed, lookupTimeout)
			}
		}
	})
}

func TestAutocompleteKeepsChoicesWithinDiscordLimits(t *testing.T) {
	hosts := &dispatchRecorder{result: contracts.DataResult(
		`[{"name":"` + strings.Repeat("h", 101) + `"},{"name":"` + strings.Repeat("h", 100) + `"}]`,
	)}
	got := autocompleteOf(t, hosts, createInteraction(focusedOption("host", "")))
	if want := []string{strings.Repeat("h", 100)}; !slices.Equal(choiceValues(got), want) || !slices.Equal(choiceNames(got), want) {
		t.Fatalf("host choices = %v, want %v", choiceValues(got), want)
	}

	models := &dispatchRecorder{result: contracts.DataResult(
		`{"models":[` +
			`{"id":"` + strings.Repeat("m", 101) + `","label":"too long an id"},` +
			`{"id":"` + strings.Repeat("m", 100) + `","label":""},` +
			`{"id":"wide","label":"` + strings.Repeat("é", 150) + `"}]}`,
	)}
	got = autocompleteOf(t, models, createInteraction(focusedOption("model", "")))
	if len(got) != 2 {
		t.Fatalf("model choices = %v, want two", choiceValues(got))
	}
	if got[0].Value != strings.Repeat("m", 100) || got[0].Name != strings.Repeat("m", 100) {
		t.Fatalf("exact-limit choice = %q / %q, want the 100 characters kept whole", got[0].Name, got[0].Value)
	}
	if got[1].Value != "wide" || got[1].Name != strings.Repeat("é", 100) {
		t.Fatalf("wide choice = %q / %q, want the name cut to 100 characters", got[1].Name, got[1].Value)
	}
	if utf8.RuneCountInString(got[1].Name) != 100 {
		t.Fatalf("name has %d characters, want 100", utf8.RuneCountInString(got[1].Name))
	}
}

type answerLog struct {
	paths  []string
	bodies []string
}

func (a *answerLog) RoundTrip(req *http.Request) (*http.Response, error) {
	body, err := io.ReadAll(req.Body)
	if err != nil {
		return nil, err
	}
	a.paths = append(a.paths, req.URL.Path)
	a.bodies = append(a.bodies, string(body))
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": {"application/json"}},
		Body:       io.NopCloser(strings.NewReader(`{}`)),
		Request:    req,
	}, nil
}

func autocompleteSlash(t *testing.T, ctrl gateway.SessionControl) (*slash, *answerLog) {
	t.Helper()
	answers := &answerLog{}
	client := dctl.New("t", "chan", dctl.WithHTTPClient(&http.Client{Transport: answers}))
	s := newSlash(client.Interactions(), nil, noGatewaySocket, "t", testAllowStore(t), nil, testMessages(), testLog())
	s.ctrl = ctrl
	return s, answers
}

func autocompleteFrom(userID string, option ...dctl.InteractionOption) dctl.Interaction {
	ix := createInteraction(option...)
	ix.Type = dctl.InteractionAutocomplete
	ix.ID = "i1"
	ix.Member = dctl.Member{User: dctl.Author{ID: userID}}
	return ix
}

func TestAutocompleteIsRefusedToAUserOutsideTheAllowList(t *testing.T) {
	ctrl := &dispatchRecorder{result: contracts.DataResult(`[{"name":"build1"}]`)}
	s, answers := autocompleteSlash(t, ctrl)
	s.allow.Global = []string{"u1"}

	s.onInteraction(context.Background(), autocompleteFrom("u9", focusedOption("host", "")))

	if len(ctrl.args) != 0 {
		t.Fatalf("a stranger's autocomplete dispatched %v, want none", ctrl.args)
	}
	if len(answers.bodies) != 1 || !strings.Contains(answers.bodies[0], `"choices":[]`) {
		t.Fatalf("answers = %v, want one empty choice list", answers.bodies)
	}
}

func TestAutocompleteOfAnAllowedUserRunsUnderHisPrincipal(t *testing.T) {
	ctrl := &dispatchRecorder{result: contracts.DataResult(`[{"name":"build1"}]`)}
	s, answers := autocompleteSlash(t, ctrl)
	s.allow.Global = []string{"u1"}

	s.onInteraction(context.Background(), autocompleteFrom("u1", focusedOption("host", "")))

	if !slices.Equal(ctrl.principals, []string{"discord:u1"}) {
		t.Fatalf("principals = %v, want the lookup run as discord:u1", ctrl.principals)
	}
	if len(answers.bodies) != 1 || !strings.Contains(answers.bodies[0], `"value":"build1"`) {
		t.Fatalf("answers = %v, want build1 offered", answers.bodies)
	}
}
