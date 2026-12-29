package discord

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Herrscherd/dctl"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
)

const (
	hostOption     = "host"
	modelOption    = "model"
	modelsCommand  = "models"
	projectCommand = "project"
	projectOption  = "project"
	listVerb       = "list"
	jsonFlag       = "--json"
	lookupTimeout  = 2 * time.Second
	choiceCharsMax = 100
)

type hostEntry struct {
	Name string `json:"name"`
}

type modelsListing struct {
	Models []modelEntry `json:"models"`
}

type modelEntry struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

func (s *slash) autoHosts(ctx context.Context, typed string) []dctl.AutocompleteChoice {
	hosts, ok := listJSON[[]hostEntry](ctx, s.ctrl, s.log, []string{hostOption, listVerb, jsonFlag})
	if !ok {
		return nil
	}
	var out []dctl.AutocompleteChoice
	for _, host := range hosts {
		if host.Name == "" || !matchesTyped(typed, host.Name) {
			continue
		}
		if choice, ok := choiceFor(host.Name, host.Name); ok {
			out = append(out, choice)
		}
	}
	return out
}

func (s *slash) autoModels(ctx context.Context, typed string) []dctl.AutocompleteChoice {
	listing, ok := listJSON[modelsListing](ctx, s.ctrl, s.log, []string{modelsCommand, listVerb, jsonFlag})
	if !ok {
		return nil
	}
	var out []dctl.AutocompleteChoice
	for _, model := range listing.Models {
		if model.ID == "" || !matchesTyped(typed, model.ID, model.Label) {
			continue
		}
		if choice, ok := choiceFor(labelOrID(model), model.ID); ok {
			out = append(out, choice)
		}
	}
	return out
}

func labelOrID(model modelEntry) string {
	if model.Label != "" {
		return model.Label
	}
	return model.ID
}

func choiceFor(name, value string) (dctl.AutocompleteChoice, bool) {
	if utf8.RuneCountInString(value) > choiceCharsMax {
		return dctl.AutocompleteChoice{}, false
	}
	return dctl.AutocompleteChoice{Name: truncateRunes(name, choiceCharsMax), Value: value}, true
}

func (s *slash) autoProject(ctx context.Context, ix dctl.Interaction) ([]dctl.AutocompleteChoice, error) {
	_, typed, _ := ix.Data.Focused()
	return s.autoProjects(ctx, typed), nil
}

func (s *slash) autoProjects(ctx context.Context, typed string) []dctl.AutocompleteChoice {
	var out []dctl.AutocompleteChoice
	for _, project := range listProjects(ctx, s.ctrl, s.log) {
		if project.Name == "" || !matchesTyped(typed, project.Name) {
			continue
		}
		if choice, ok := choiceFor(project.Name, project.Name); ok {
			out = append(out, choice)
		}
	}
	return out
}

func listProjects(ctx context.Context, ctrl gateway.SessionControl, log *slog.Logger) []contracts.ProjectInfo {
	projects, _ := tryListProjects(ctx, ctrl, log)
	return projects
}

func tryListProjects(ctx context.Context, ctrl gateway.SessionControl, log *slog.Logger) ([]contracts.ProjectInfo, bool) {
	return listJSON[[]contracts.ProjectInfo](ctx, ctrl, log, []string{projectCommand, listVerb, jsonFlag})
}

func listJSON[T any](ctx context.Context, ctrl gateway.SessionControl, log *slog.Logger, args []string) (T, bool) {
	var into T
	if ctrl == nil {
		return into, false
	}
	lookupCtx, cancel := context.WithTimeout(ctx, lookupTimeout)
	defer cancel()
	result, err := ctrl.Dispatch(lookupCtx, args)
	if err != nil {
		log.Debug("autocomplete lookup failed", "err", err)
		return into, false
	}
	raw, isText := result.Data().(string)
	if !isText {
		return into, false
	}
	if err := json.Unmarshal([]byte(raw), &into); err != nil {
		log.Warn("autocomplete lookup unreadable", "err", err)
		return into, false
	}
	return into, true
}

func matchesTyped(typed string, candidates ...string) bool {
	typed = strings.ToLower(typed)
	if typed == "" {
		return true
	}
	for _, candidate := range candidates {
		if strings.Contains(strings.ToLower(candidate), typed) {
			return true
		}
	}
	return false
}

func truncateRunes(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit])
}
