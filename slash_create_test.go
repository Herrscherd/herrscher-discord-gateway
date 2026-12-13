package discord

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/Herrscherd/dctl"
	contracts "github.com/Herrscherd/herrscher-contracts"
)

type dispatchRecorder struct {
	contracts.SessionControl

	args     [][]string
	result   contracts.Result
	err      error
	sessions []contracts.SessionInfo
}

func (d *dispatchRecorder) Dispatch(_ context.Context, args []string) (contracts.Result, error) {
	d.args = append(d.args, args)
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
		`{"models":[{"id":"claude-opus-5-5","label":"Claude Opus 5.5"},{"id":"gpt-x","label":""}]}`)}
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
		`{"models":[{"id":"claude-opus-5-5","label":"Claude Opus 5.5"},{"id":"claude-haiku-5-5","label":"Claude Haiku 5.5"}]}`)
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
