package discord

import (
	"fmt"
	"log/slog"
	"slices"
	"strconv"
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

type bannerStyle uint8

const (
	bannerShort bannerStyle = iota + 1
	bannerFull
	bannerOff

	defaultBannerStyle = bannerShort
)

func bannerStyles() []bannerStyle {
	return []bannerStyle{bannerShort, bannerFull, bannerOff}
}

func (s bannerStyle) String() string {
	switch s {
	case bannerShort:
		return "short"
	case bannerFull:
		return "full"
	case bannerOff:
		return offWord
	}
	return strconv.Itoa(int(s))
}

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
	word := strings.ToLower(strings.TrimSpace(raw))
	if word == "" {
		return defaultBannerStyle
	}
	if style, ok := parseWord(word, bannerStyles()); ok {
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
