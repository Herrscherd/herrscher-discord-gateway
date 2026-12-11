package discord

import (
	"context"
	"net/http"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

const (
	ownerSettingKey = "owner"
	ownerSettingEnv = "DISCORD_USER_ID"
)

func setupDeclaration() *contracts.SetupDeclaration {
	return &contracts.SetupDeclaration{
		Module:      "github.com/Herrscherd/herrscher-discord-gateway",
		About:       "discord.setup.about",
		Order:       1,
		Recommended: true,
		Screen: &contracts.SetupScreen{
			Intro: "discord.setup.intro",
			Modes: []contracts.SetupMode{{
				Fields: []contracts.SetupField{
					{Key: botSettingKey, Env: botSettingEnv, Label: "discord.setup.token", Hint: "discord.setup.token_hint", Secret: true, Required: true},
					{Key: ownerSettingKey, Env: ownerSettingEnv, Label: "discord.setup.user", Hint: "discord.setup.user_hint"},
				},
				Action: "discord.setup.probe",
				Check:  contracts.SetupCheck{Reads: []string{botSettingKey}, Background: true, Run: checkSetupToken},
			}},
		},
	}
}

func checkSetupToken(ctx context.Context, probe contracts.SetupProbe) contracts.SetupResult {
	token := probe.Values[botSettingKey]
	if strings.TrimSpace(token) == "" {
		return contracts.SetupResult{Message: contracts.SetupMessage{Key: "discord.setup.empty"}}
	}
	var user struct {
		Username string `json:"username"`
	}
	status, err := probe.GetJSON(ctx, discordAPIBase+"/users/@me", http.Header{"Authorization": {"Bot " + token}}, &user)
	switch {
	case err != nil:
		return contracts.SetupResult{Err: err}
	case status == http.StatusUnauthorized:
		return contracts.SetupResult{Message: contracts.SetupMessage{Key: "discord.setup.refused"}}
	case status != http.StatusOK:
		return contracts.SetupResult{Err: contracts.ErrSetupStatus}
	}
	return contracts.SetupResult{State: contracts.SetupPassed, Message: contracts.SetupMessage{Key: "discord.setup.ok", Params: map[string]any{"Name": user.Username}}}
}
