package discord

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/Herrscherd/dctl"
)

const (
	hostOption  = "host"
	modelOption = "model"
	listVerb    = "list"
	jsonFlag    = "--json"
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
	var hosts []hostEntry
	if !s.listJSON(ctx, []string{hostOption, listVerb, jsonFlag}, &hosts) {
		return nil
	}
	var out []dctl.AutocompleteChoice
	for _, host := range hosts {
		if host.Name != "" && matchesTyped(typed, host.Name) {
			out = append(out, dctl.AutocompleteChoice{Name: host.Name, Value: host.Name})
		}
	}
	return out
}

func (s *slash) autoModels(ctx context.Context, typed string) []dctl.AutocompleteChoice {
	var listing modelsListing
	if !s.listJSON(ctx, []string{"models", listVerb, jsonFlag}, &listing) {
		return nil
	}
	var out []dctl.AutocompleteChoice
	for _, model := range listing.Models {
		if model.ID != "" && matchesTyped(typed, model.ID, model.Label) {
			out = append(out, dctl.AutocompleteChoice{Name: labelOrID(model), Value: model.ID})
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

func (s *slash) listJSON(ctx context.Context, args []string, into any) bool {
	if s.ctrl == nil {
		return false
	}
	result, err := s.ctrl.Dispatch(ctx, args)
	if err != nil {
		s.log.Warn("autocomplete lookup failed", "err", err)
		return false
	}
	raw, isText := result.Data().(string)
	if !isText {
		return false
	}
	if err := json.Unmarshal([]byte(raw), into); err != nil {
		s.log.Warn("autocomplete lookup unreadable", "err", err)
		return false
	}
	return true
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
