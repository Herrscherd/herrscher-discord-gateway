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
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/plugin"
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
	manifest := gatewayManifest()
	manifest.Status = contracts.StatusLive
	manifest.Config = []contracts.Setting{
		{Key: botSettingKey, Env: botSettingEnv, Help: "discord.setting.token", Required: true},
		{Key: ownerSettingKey, Env: ownerSettingEnv, Help: "discord.setting.owner"},
		{Key: "allowed_users", Env: "DISCORD_ALLOWED_USERS", Help: "discord.setting.allowed_users"},
		{Key: "allowed_roles", Env: "DISCORD_ALLOWED_ROLES", Help: "discord.setting.allowed_roles"},
		{Key: "allowed_channels", Env: "DISCORD_ALLOWED_CHANNELS", Help: "discord.setting.allowed_channels"},
		{Key: "ignored_channels", Env: "DISCORD_IGNORED_CHANNELS", Help: "discord.setting.ignored_channels"},
		{Key: "allow_all_users", Env: "DISCORD_ALLOW_ALL_USERS", Help: "discord.setting.allow_all_users"},
		{Key: botsSettingKey, Env: botsSettingEnv, Help: "discord.setting.allow_bots"},
		{Key: "require_mention", Env: "DISCORD_REQUIRE_MENTION", Help: "discord.setting.require_mention"},
		{Key: "thread_require_mention", Env: "DISCORD_THREAD_REQUIRE_MENTION", Help: "discord.setting.thread_require_mention"},
		{Key: "free_response_channels", Env: "DISCORD_FREE_RESPONSE_CHANNELS", Help: "discord.setting.free_response_channels"},
		{Key: "sessions_per_user", Env: "DISCORD_SESSIONS_PER_USER", Help: "discord.setting.sessions_per_user"},
		{Key: "thread_sessions_per_user", Env: "DISCORD_THREAD_SESSIONS_PER_USER", Help: "discord.setting.thread_sessions_per_user"},
		{Key: "agent", Env: "DISCORD_AGENT", Help: "discord.setting.agent"},
		{Key: verbositySettingKey, Env: verbositySettingEnv, Help: "discord.setting.verbosity"},
		{Key: bannerSettingKey, Env: bannerSettingEnv, Help: "discord.setting.banner"},
		{Key: "context_messages", Env: "DISCORD_CONTEXT_MESSAGES", Help: "discord.setting.context_messages"},
		{Key: "playbook", Env: "DISCORD_PLAYBOOK", Help: "discord.setting.playbook"},
		{Key: "tidy_pings", Env: "DISCORD_TIDY_PINGS", Help: "discord.setting.tidy_pings"},
		{Key: headsSetting, Env: headsEnv, Help: "discord.setting.heads_file"},
		{Key: "message_deletes", Env: "DISCORD_MESSAGE_DELETES", Help: "discord.setting.message_deletes"},
	}
	plugin.Register(plugin.Plugin{
		Manifest: manifest,
		Gateway: func(ctx context.Context, cfg contracts.PluginConfig) (plugin.GatewaySet, error) {
			return NewGatewaySet(ctx, cfg, slog.Default())
		},
		Skills:  shipSkills,
		Catalog: localeRoot{},
		UI:      uiFolder{},
		Setup:   setupDeclaration(),
		Probe:   newHealthProbe(discordAPIBase, http.DefaultClient),
	})
}

func shipSkills(context.Context, contracts.PluginConfig) (fs.FS, error) { return embeddedSkills() }

func gatewayMessages(cfg contracts.PluginConfig, log *slog.Logger) (messages, error) {
	msgs, err := messagesFromEnv(log)
	if err != nil {
		return messages{}, err
	}
	return msgs.withHeadsFile(cfg.Get(headsSetting))
}

func messagesFromEnv(log *slog.Logger) (messages, error) {
	return operatorMessages(os.Getenv(i18n.OperatorLanguageEnv), log)
}

func operatorMessages(raw string, log *slog.Logger) (messages, error) {
	return newMessages(i18n.OperatorLanguage(raw, log), log)
}

// NewGatewaySet builds the Discord channel from config: it wires the outbound
// gateway, the read/status reader, the channel admin and the reachability prober.
func NewGatewaySet(ctx context.Context, cfg contracts.PluginConfig, log *slog.Logger) (plugin.GatewaySet, error) {
	log = log.With("gateway", gatewayKind)
	msgs, err := gatewayMessages(cfg, log)
	if err != nil {
		return plugin.GatewaySet{}, err
	}
	run := lifetimeFrom(ctx)
	token := cfg.Get(botSettingKey)
	owner := cfg.Get("owner")
	bot := dctl.New(token, "", dctl.WithGlobalCommands())
	voices := newVoiceBots(bot)
	chatGateway := NewGateway(voicedClient{voices}, run, msgs, log)
	chatGateway.voices = voices
	chatGateway.owner = owner
	chatGateway.dms = newDMChannels(token, discordAPIBase, &http.Client{Timeout: dmRequestTimeout})
	plat := NewPlatform(voices)
	bindPath, err := bindStorePath()
	if err != nil {
		return plugin.GatewaySet{}, err
	}
	binds := newBindStore(bindPath, log)
	plat.binds = binds

	level := verbositySetting().read(cfg.Get(verbositySettingKey), msgs)
	chatGateway.langs = sessionLanguages{ctrl: func() gateway.SessionControl { return chatGateway.slash.ctrl }, binds: binds}
	sinks := newSinks(sinkWiring{
		run:   run,
		rc:    renderAdapter{plat},
		owner: owner,
		tidy:  switchSetting(cfg.Get("tidy_pings"), false),
		base:  msgs,
		langs: chatGateway.langs,
		rooms: roomSessions{
			nameOf:          chatGateway.sessionNameOf,
			incarnationOf:   chatGateway.incarnationOf,
			boundTo:         binds.SessionsIn,
			rememberProject: binds.RememberProject,
		},
		log: log,
	}, func(conv string) verbosity {
		if stored := binds.Level(conv); stored.isSet() {
			return stored
		}
		return level
	})
	chatGateway.sinks = sinks

	appID, err := bot.Interactions().AppID(ctx)
	if err != nil {
		return plugin.GatewaySet{}, fmt.Errorf("discord gateway: resolve application id: %w", err)
	}

	chatGateway.deletes = switchSetting(cfg.Get("message_deletes"), false)
	chatGateway.banner = bannerSetting().read(cfg.Get(bannerSettingKey), msgs)
	chatGateway.selfID = appID
	plat.selfID = appID

	allowPath, err := allowStorePath()
	if err != nil {
		return plugin.GatewaySet{}, err
	}
	chatGateway.slash = newSlash(bot.Interactions(), bot.Components(), gatewayURL, token, newAllowStore(allowPath, log), binds, msgs, log)
	chatGateway.slash.members = newMemberCache(bot.Members(), memberRolesTTL)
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

	chatGateway.slash.router = newRouter(
		func() gateway.SessionControl { return chatGateway.slash.ctrl },
		voicedClient{voices}, binds, sinks, msgs, log,
		routerConfig{
			owner:           owner,
			appID:           appID,
			voices:          voices,
			contextMessages: intSetting(cfg.Get("context_messages"), defaultContextMessages),
			playbook:        strSetting(cfg.Get("playbook"), "pr-job"),
			capabilities:    chatGateway.offeredCapabilities(),
			agent:           agent,
			access: accessSettings{
				users:    newIDSet(cfg.Get("allowed_users")),
				roles:    newIDSet(cfg.Get("allowed_roles")),
				channels: newIDSet(cfg.Get("allowed_channels")),
				ignored:  newIDSet(cfg.Get("ignored_channels")),
				allowAll: switchSetting(cfg.Get("allow_all_users"), false),
				bots:     botsSetting().read(cfg.Get(botsSettingKey), msgs),
			},
			address: address,
			scope:   scope,
		},
	)
	return plugin.GatewaySet{
		Gateway: chatGateway,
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
	number, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil || number < 0 {
		return def
	}
	return number
}

func switchSetting(v string, def bool) bool {
	switch settingWord(v) {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", offWord:
		return false
	}
	return def
}

func strSetting(value, def string) string {
	if value == "" {
		return def
	}
	return value
}
