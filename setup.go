package discord

import (
	"context"
	"net/http"
	"strings"

	"github.com/Herrscherd/herrscher-contracts/plugin"
)

const (
	ownerSettingKey = "owner"
	ownerSettingEnv = "DISCORD_USER_ID"
)

func setupDeclaration() *plugin.SetupDeclaration {
	return &plugin.SetupDeclaration{
		Module:      "github.com/Herrscherd/herrscher-discord-gateway",
		About:       "discord.setup.about",
		Order:       1,
		Recommended: true,
		Screen: &plugin.SetupScreen{
			Intro: "discord.setup.intro",
			Modes: []plugin.SetupMode{{
				Fields: []plugin.SetupField{
					{Key: botSettingKey, Env: botSettingEnv, Label: "discord.setup.token", Hint: "discord.setup.token_hint", Secret: true, Required: true},
					{Key: ownerSettingKey, Env: ownerSettingEnv, Label: "discord.setup.user", Hint: "discord.setup.user_hint"},
				},
				Action: "discord.setup.probe",
				Check:  plugin.SetupCheck{Reads: []string{botSettingKey}, Background: true, Run: checkSetupToken},
			}},
		},
	}
}

func checkSetupToken(ctx context.Context, probe plugin.SetupProbe) plugin.SetupResult {
	token := probe.Values[botSettingKey]
	if strings.TrimSpace(token) == "" {
		return plugin.SetupResult{Message: plugin.SetupMessage{Key: "discord.setup.empty"}}
	}
	var user struct {
		Username string `json:"username"`
	}
	status, err := probe.GetJSON(ctx, discordAPIBase+"/users/@me", http.Header{"Authorization": {"Bot " + token}}, &user)
	switch {
	case err != nil:
		return plugin.SetupResult{Err: err}
	case status == http.StatusUnauthorized:
		return plugin.SetupResult{Message: plugin.SetupMessage{Key: "discord.setup.refused"}}
	case status != http.StatusOK:
		return plugin.SetupResult{Err: plugin.ErrSetupStatus}
	}
	return plugin.SetupResult{State: plugin.SetupPassed, Message: plugin.SetupMessage{Key: "discord.setup.ok", Params: map[string]any{"Name": user.Username}}}
}
