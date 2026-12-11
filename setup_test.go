package discord

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

type setupSite struct {
	url    string
	header http.Header
	answer string
	err    error
	status int
}

func (s *setupSite) getJSON(_ context.Context, url string, header http.Header, into any) (int, error) {
	s.url, s.header = url, header
	if s.err != nil || into == nil {
		return s.status, s.err
	}
	return s.status, json.Unmarshal([]byte(s.answer), into)
}

func TestTheRegisteredSetupIsValid(t *testing.T) {
	plugins := contracts.Default.Plugins()
	found := false
	for index := range plugins {
		if plugins[index].Manifest.Kind != gatewayKind {
			continue
		}
		found = plugins[index].Setup != nil
		if err := contracts.ValidateSetup(&plugins[index]); err != nil {
			t.Fatalf("ValidateSetup = %v, want nil", err)
		}
	}
	if !found {
		t.Fatal("the plugin registers no setup")
	}
}

func TestSetupChecksTheBotToken(t *testing.T) {
	cases := map[string]struct {
		site    setupSite
		token   string
		state   contracts.SetupState
		message string
		err     error
	}{
		"accepted": {site: setupSite{status: http.StatusOK, answer: `{"username":"herrscher-bot"}`}, token: "good", state: contracts.SetupPassed, message: "discord.setup.ok"},
		"refused":  {site: setupSite{status: http.StatusUnauthorized, answer: "{}"}, token: "bad", message: "discord.setup.refused"},
		"outage":   {site: setupSite{status: http.StatusBadGateway, answer: "{}"}, token: "good", err: contracts.ErrSetupStatus},
		"empty":    {token: " ", message: "discord.setup.empty"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			got := checkSetupToken(t.Context(), contracts.SetupProbe{Values: map[string]string{botSettingKey: tc.token}, GetJSON: tc.site.getJSON})
			if got.State != tc.state || got.Message.Key != tc.message || !errors.Is(got.Err, tc.err) {
				t.Fatalf("check = %+v, want state %d, message %q, err %v", got, tc.state, tc.message, tc.err)
			}
			if tc.state == contracts.SetupPassed && (got.Message.Params["Name"] != "herrscher-bot" || tc.site.url != "https://discord.com/api/v10/users/@me" || tc.site.header.Get("Authorization") != "Bot good") {
				t.Fatalf("asked %s with %v, got %+v", tc.site.url, tc.site.header, got)
			}
		})
	}
}
