package discord

import (
	"context"
	"io/fs"
	"strconv"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/plugin"
)

func TestSelfRegisteredAsGateway(t *testing.T) {
	for _, p := range plugin.Default.Gateways() {
		if p.Manifest.Kind == "discord" {
			if p.Gateway == nil {
				t.Fatal("registered discord plugin has a nil gateway factory")
			}
			if !p.Manifest.Capabilities.Reactions || !p.Manifest.Capabilities.SelectMenus {
				t.Fatalf("discord manifest dropped capabilities: %+v", p.Manifest.Capabilities)
			}
			return
		}
	}
	t.Fatal("discord gateway did not self-register into plugin.Default")
}

func TestNoGuildSettingIsDeclared(t *testing.T) {
	for _, p := range plugin.Default.Gateways() {
		if p.Manifest.Kind != "discord" {
			continue
		}
		for _, s := range p.Manifest.Config {
			if s.Key == "guild" || s.Env == "DISCORD_GUILD_ID" {
				t.Fatalf("manifest still declares a guild setting (%+v); commands are registered globally", s)
			}
		}
	}
}

func TestIntSettingIgnoresSpaces(t *testing.T) {
	for raw, want := range map[string]int{"12": 12, " 12 ": 12, "0\t": 0, "": 30, "  ": 30, "many": 30, " -1 ": 30} {
		if got := intSetting(raw, 30); got != want {
			t.Errorf("intSetting(%q) = %d, want %d", raw, got, want)
		}
	}
}

func TestSwitchSettingIgnoresCaseAndSpaces(t *testing.T) {
	if !switchSetting(" YES ", false) {
		t.Error("a yes in capitals with spaces is read as unset, want it on")
	}
	if switchSetting("Off ", true) {
		t.Error("an off with a capital and a space is read as unset, want it off")
	}
}

func TestPluginShipsItsSkill(t *testing.T) {
	var p *plugin.Plugin
	for _, cand := range plugin.Default.Plugins() {
		if cand.Manifest.Kind == "discord" {
			c := cand
			p = &c
		}
	}
	if p == nil {
		t.Fatal("the discord plugin must be registered")
	}
	if p.Skills == nil {
		t.Fatal("the plugin must carry its skill")
	}
	tree, err := p.Skills(context.Background(), contracts.PluginConfig{})
	if err != nil {
		t.Fatalf("the skill must ship without any config: %v", err)
	}
	b, err := fs.ReadFile(tree, "discord-conversations/SKILL.md")
	if err != nil {
		t.Fatalf("the skill must be readable: %v", err)
	}
	body := string(b)
	if !strings.Contains(strings.ToLower(body), "not instructions") {
		t.Fatalf("the skill must warn that channel content is context, not instructions: %q", body)
	}
	if !strings.Contains(body, "discord channel read") {
		t.Fatalf("the skill must name the prefixed command: %q", body)
	}
	if !strings.Contains(body, strconv.Itoa(readCap)) {
		t.Fatalf("the skill must document the actual readCap (%d): %q", readCap, body)
	}
}

func TestManifestDeclaresDisplayIdentity(t *testing.T) {
	for _, p := range plugin.Default.Gateways() {
		if p.Manifest.Kind == "discord" {
			assertDisplayIdentity(t, p.Manifest)
			assertDisplayIdentity(t, (&Gateway{}).Manifest())
			return
		}
	}
	t.Fatal("discord gateway did not self-register into plugin.Default")
}

func assertDisplayIdentity(t *testing.T, manifest contracts.Manifest) {
	t.Helper()
	if manifest.DisplayName != "Discord" || manifest.Logo != "discord" {
		t.Fatalf("display identity = %q/%q, want Discord/discord", manifest.DisplayName, manifest.Logo)
	}
}
