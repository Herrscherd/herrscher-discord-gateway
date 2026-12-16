package discord

import (
	"fmt"
	"log/slog"
	"slices"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
)

const (
	bannerSettingKey = "banner"
	bannerSettingEnv = "DISCORD_BANNER"

	shortBannerKey       = "discord.notice.session.banner.short"
	shortBannerNoProjKey = "discord.notice.session.banner.short_no_project"
	hiddenBaseKey        = "discord.notice.session.base_ignored_hidden"
	hiddenBaseSharedKey  = "discord.notice.session.base_ignored_shared_hidden"
	bannerNameParam      = "Name"
	bannerProjectParam   = "Project"
)

type bannerStyle string

const (
	bannerShort bannerStyle = "short"
	bannerFull  bannerStyle = "full"
	bannerOff   bannerStyle = "off"

	defaultBannerStyle = bannerShort
)

func sessionBannerCodes() []contracts.Code {
	return []contracts.Code{
		contracts.CodeSessionBannerNotGit,
		contracts.CodeSessionBannerNotGitModel,
		contracts.CodeSessionBannerShared,
		contracts.CodeSessionBannerSharedModel,
		contracts.CodeSessionBannerWorktree,
		contracts.CodeSessionBannerWorktreeModel,
		contracts.CodeSessionBannerNoRepoWorktree,
		contracts.CodeSessionBannerNoRepoWorktreeModel,
		contracts.CodeSessionBannerNoRepoShared,
		contracts.CodeSessionBannerNoRepoSharedModel,
		contracts.CodeSessionBannerNoRepoNotGit,
		contracts.CodeSessionBannerNoRepoNotGitModel,
	}
}

func bannerSetting(raw string, log *slog.Logger) bannerStyle {
	style := bannerStyle(strings.ToLower(strings.TrimSpace(raw)))
	switch style {
	case "":
		return defaultBannerStyle
	case bannerShort, bannerFull, bannerOff:
		return style
	}
	log.Warn("DISCORD_BANNER is not short, full or off, the session banner stays short", "value", raw)
	return defaultBannerStyle
}

func isSessionBanner(code contracts.Code) bool {
	return slices.Contains(sessionBannerCodes(), code)
}

func isIgnoredBase(code contracts.Code) bool {
	return code == contracts.CodeSessionBaseIgnored || code == contracts.CodeSessionBaseIgnoredShared
}

func isSessionSetup(code contracts.Code) bool {
	return isIgnoredBase(code) || isSessionBanner(code)
}

func (s bannerStyle) publishes(code contracts.Code) bool {
	return s != bannerOff || !isSessionSetup(code)
}

func (s bannerStyle) render(msgs messages, lang i18n.Language, notice contracts.Notice) (string, error) {
	if s != bannerShort {
		return msgs.channelNotice(lang, notice)
	}
	if notice.Code == contracts.CodeSessionBaseIgnored {
		return msgs.sayIn(lang, hiddenBaseKey, nil), nil
	}
	if notice.Code == contracts.CodeSessionBaseIgnoredShared {
		return msgs.sayIn(lang, hiddenBaseSharedKey, nil), nil
	}
	if isSessionBanner(notice.Code) {
		return msgs.shortBanner(lang, notice)
	}
	return msgs.channelNotice(lang, notice)
}

func (m messages) shortBanner(lang i18n.Language, notice contracts.Notice) (string, error) {
	if _, err := m.renderer.Render(lang, notice); err != nil {
		return "", fmt.Errorf("render notice %s: %w", notice.Code.Key(), err)
	}
	params := noticeParams(lang, notice)
	shown := map[string]any{bannerNameParam: params[bannerNameParam]}
	if project, ok := params[bannerProjectParam]; ok {
		shown[bannerProjectParam] = project
		return m.sayIn(lang, shortBannerKey, shown), nil
	}
	return m.sayIn(lang, shortBannerNoProjKey, shown), nil
}
