package discord

import (
	"context"
	"embed"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/Herrscherd/dctl"
	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
)

//go:embed skills
var skillsFS embed.FS

const (
	defaultContextMessages = 30
	stateDirPerm           = 0o700
)

func embeddedSkills() (fs.FS, error) {
	sub, err := fs.Sub(skillsFS, "skills")
	if err != nil {
		return nil, fmt.Errorf("discord gateway: embedded skills tree: %w", err)
	}
	return sub, nil
}

func init() {
	contracts.Register(contracts.Plugin{
		Manifest: contracts.Manifest{
			Kind:         gatewayKind,
			DisplayName:  "Discord",
			Logo:         "discord",
			Category:     contracts.CategoryGateway,
			Status:       contracts.StatusLive,
			Capabilities: contracts.Capabilities{Reactions: true, SelectMenus: true, Replies: true},
			Config: []contracts.Setting{
				{Key: botSettingKey, Env: botSettingEnv, Help: "discord.setting.token", Required: true},
				{Key: ownerSettingKey, Env: ownerSettingEnv, Help: "discord.setting.owner"},
				{Key: "allowed_users", Env: "DISCORD_ALLOWED_USERS", Help: "discord.setting.allowed_users"},
				{Key: "allowed_roles", Env: "DISCORD_ALLOWED_ROLES", Help: "discord.setting.allowed_roles"},
				{Key: "allowed_channels", Env: "DISCORD_ALLOWED_CHANNELS", Help: "discord.setting.allowed_channels"},
				{Key: "ignored_channels", Env: "DISCORD_IGNORED_CHANNELS", Help: "discord.setting.ignored_channels"},
				{Key: "allow_all_users", Env: "DISCORD_ALLOW_ALL_USERS", Help: "discord.setting.allow_all_users"},
				{Key: "allow_bots", Env: "DISCORD_ALLOW_BOTS", Help: "discord.setting.allow_bots"},
				{Key: "require_mention", Env: "DISCORD_REQUIRE_MENTION", Help: "discord.setting.require_mention"},
				{Key: "thread_require_mention", Env: "DISCORD_THREAD_REQUIRE_MENTION", Help: "discord.setting.thread_require_mention"},
				{Key: "free_response_channels", Env: "DISCORD_FREE_RESPONSE_CHANNELS", Help: "discord.setting.free_response_channels"},
				{Key: "sessions_per_user", Env: "DISCORD_SESSIONS_PER_USER", Help: "discord.setting.sessions_per_user"},
				{Key: "thread_sessions_per_user", Env: "DISCORD_THREAD_SESSIONS_PER_USER", Help: "discord.setting.thread_sessions_per_user"},
				{Key: "agent", Env: "DISCORD_AGENT", Help: "discord.setting.agent"},
				{Key: "verbosity", Env: "DISCORD_VERBOSITY", Help: "discord.setting.verbosity"},
				{Key: bannerSettingKey, Env: bannerSettingEnv, Help: "discord.setting.banner"},
				{Key: "context_messages", Env: "DISCORD_CONTEXT_MESSAGES", Help: "discord.setting.context_messages"},
				{Key: "playbook", Env: "DISCORD_PLAYBOOK", Help: "discord.setting.playbook"},
				{Key: "tidy_pings", Env: "DISCORD_TIDY_PINGS", Help: "discord.setting.tidy_pings"},
				{Key: headsSetting, Env: headsEnv, Help: "discord.setting.heads_file"},
				{Key: "message_deletes", Env: "DISCORD_MESSAGE_DELETES", Help: "discord.setting.message_deletes"},
			},
		},
		Gateway: func(ctx context.Context, cfg contracts.PluginConfig) (contracts.GatewaySet, error) {
			return NewGatewaySet(ctx, cfg, slog.Default())
		},
		Skills:  shipSkills,
		Catalog: localeRoot{},
		Setup:   setupDeclaration(),
		Probe:   newHealthProbe(discordAPIBase, http.DefaultClient),
	})
}

func shipSkills(context.Context, contracts.PluginConfig) (fs.FS, error) { return embeddedSkills() }

const operatorLanguageEnv = "HERRSCHER_LANG"

func gatewayMessages(cfg contracts.PluginConfig, log *slog.Logger) (messages, error) {
	msgs, err := messagesFromEnv(log)
	if err != nil {
		return messages{}, err
	}
	return msgs.withHeadsFile(cfg.Get(headsSetting))
}

func messagesFromEnv(log *slog.Logger) (messages, error) {
	return operatorMessages(os.Getenv(operatorLanguageEnv), log)
}

func operatorMessages(raw string, log *slog.Logger) (messages, error) {
	return newMessages(operatorLanguage(raw, log), log)
}

func operatorLanguage(raw string, log *slog.Logger) i18n.Language {
	if raw == "" {
		return i18n.English
	}
	lang, err := i18n.ParseLanguage(raw)
	if err != nil {
		log.Warn("HERRSCHER_LANG is not a supported language, the gateway's texts stay in English", "value", raw, "err", err)
		return i18n.English
	}
	return lang
}

// NewGatewaySet builds the Discord channel from config: it wires the outbound
// gateway, the read/status reader, the channel admin and the reachability prober.
func NewGatewaySet(ctx context.Context, cfg contracts.PluginConfig, log *slog.Logger) (contracts.GatewaySet, error) {
	log = log.With("gateway", gatewayKind)
	msgs, err := gatewayMessages(cfg, log)
	if err != nil {
		return contracts.GatewaySet{}, err
	}
	run := lifetimeFrom(ctx)
	token := cfg.Get(botSettingKey)
	owner := cfg.Get("owner")
	bot := dctl.New(token, "", dctl.WithGlobalCommands())
	voices := newVoiceBots(bot)
	gateway := NewGateway(voicedClient{voices}, run, msgs, log)
	gateway.voices = voices
	gateway.owner = owner
	gateway.dms = newDMChannels(token, discordAPIBase, &http.Client{Timeout: dmRequestTimeout})
	plat := NewPlatform(voices)
	bindPath, err := bindStorePath()
	if err != nil {
		return contracts.GatewaySet{}, err
	}
	binds := newBindStore(bindPath, log)
	plat.binds = binds

	level := verbositySetting(cfg.Get("verbosity"))
	sinks := newSinks(run, renderAdapter{plat}, func(conv string) string {
		if v := binds.Level(conv); v != "" {
			return v
		}
		return level
	}, owner, switchSetting(cfg.Get("tidy_pings"), false), msgs, log)
	sinks.nameOf = gateway.sessionNameOf
	sinks.sessionsIn = binds.SessionsIn
	langs := sessionLanguages{ctrl: func() contracts.SessionControl { return gateway.slash.ctrl }, binds: binds}
	gateway.langs = langs
	sinks.langs = langs
	gateway.sinks = sinks
	plat.sinks = sinks

	appID, err := bot.Interactions().AppID(ctx)
	if err != nil {
		return contracts.GatewaySet{}, fmt.Errorf("discord gateway: resolve application id: %w", err)
	}

	gateway.deletes = switchSetting(cfg.Get("message_deletes"), false)
	gateway.banner = bannerSetting(cfg.Get(bannerSettingKey), log)
	gateway.selfID = appID
	plat.selfID = appID

	allowPath, err := allowStorePath()
	if err != nil {
		return contracts.GatewaySet{}, err
	}
	gateway.slash = newSlash(bot.Interactions(), bot.Components(), gatewayURL, token, newAllowStore(allowPath, log), binds, msgs, log)
	gateway.slash.members = newMemberCache(bot.Members(), memberRolesTTL)
	address := defaultAddress(appID)
	address.requireMention = switchSetting(cfg.Get("require_mention"), address.requireMention)
	address.threadRequireMention = switchSetting(cfg.Get("thread_require_mention"), address.threadRequireMention)
	address.free = newIDSet(cfg.Get("free_response_channels"))

	scope := defaultScope()
	scope.groupPerUser = switchSetting(cfg.Get("sessions_per_user"), scope.groupPerUser)
	scope.threadPerUser = switchSetting(cfg.Get("thread_sessions_per_user"), scope.threadPerUser)

	agent := cfg.Get("agent")
	if !address.free.empty() && agent == "" {
		log.Warn("free response channels set without an agent, so replies there get no persona gating their tools")
	}

	gateway.slash.router = newRouter(
		func() contracts.SessionControl { return gateway.slash.ctrl },
		voicedClient{voices}, binds, sinks, msgs, log,
		routerConfig{
			owner:           owner,
			appID:           appID,
			voices:          voices,
			contextMessages: intSetting(cfg.Get("context_messages"), defaultContextMessages),
			playbook:        strSetting(cfg.Get("playbook"), "pr-job"),
			capabilities:    gateway.offeredCapabilities(),
			agent:           agent,
			access: accessSettings{
				users:    newIDSet(cfg.Get("allowed_users")),
				roles:    newIDSet(cfg.Get("allowed_roles")),
				channels: newIDSet(cfg.Get("allowed_channels")),
				ignored:  newIDSet(cfg.Get("ignored_channels")),
				allowAll: switchSetting(cfg.Get("allow_all_users"), false),
				bots:     botsSetting(cfg.Get("allow_bots")),
			},
			address: address,
			scope:   scope,
		},
	)
	return contracts.GatewaySet{
		Gateway: gateway,
		Reader:  plat,
		Admin:   NewChannelAdmin(voices),
		Prober:  NewProber(bot),
	}, nil
}

func stateDir() (string, error) {
	dir := os.Getenv("DCTL_STATE_DIR")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("locate the state directory: %w", err)
		}
		dir = filepath.Join(home, ".config", "dctl")
	}
	if err := os.MkdirAll(filepath.Clean(dir), stateDirPerm); err != nil {
		return "", fmt.Errorf("create the state directory: %w", err)
	}
	return dir, nil
}

func allowStorePath() (string, error) {
	return storePath("discord-allow.json")
}

func bindStorePath() (string, error) {
	return storePath("discord-router.json")
}

func storePath(name string) (string, error) {
	dir, err := stateDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, name), nil
}

func intSetting(v string, def int) int {
	number, err := strconv.Atoi(v)
	if err != nil || number < 0 {
		return def
	}
	return number
}

func knownLevel(v string) bool {
	switch v {
	case levelSilent, levelQuiet, levelActions, levelFull:
		return true
	}
	return false
}

func verbositySetting(raw string) string {
	if knownLevel(raw) {
		return raw
	}
	return defaultLevel
}

func switchSetting(v string, def bool) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	}
	return def
}

func botsSetting(v string) string {
	if lower := strings.ToLower(strings.TrimSpace(v)); knownBotPolicy(lower) {
		return lower
	}
	return botsNone
}

func strSetting(value, def string) string {
	if value == "" {
		return def
	}
	return value
}
