package discord

import (
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"path"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
)

//go:embed locales
var localeFS embed.FS

const (
	countArg             = "Count"
	idArg                = "ID"
	detailArg            = "Detail"
	nameArg              = "Name"
	detailMaxRunes       = 1500
	zeroWidthSpace       = "\u200b"
	channelMentionFormat = "<#%s>"
	noticeKeyPrefix      = "discord.notice."
	unexpectedKey        = "discord.notice.unexpected"
	noDetailKey          = "discord.notice.no_detail"
	renderFailedKey      = "discord.notice.render_failed"
	failedKey            = "discord.notice.failed"
	unknownChannelKey    = "discord.channel.unknown"
)

var errUndeclaredKey = errors.New("undeclared message key")

type messages struct {
	catalog  *i18n.Catalog
	renderer *contracts.Renderer
	heads    heads
	lang     i18n.Language
	log      *slog.Logger
}

type localeRoot struct{}

func (localeRoot) Open(name string) (fs.File, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrInvalid}
	}
	return localeFS.Open(path.Join("locales", name))
}

func newMessages(lang i18n.Language, log *slog.Logger) (messages, error) {
	catalog, err := i18n.NewCatalog(log, localeRoot{})
	if err != nil {
		return messages{}, fmt.Errorf("discord gateway: message catalog: %w", err)
	}
	tables, err := embeddedHeads()
	if err != nil {
		return messages{}, err
	}
	return messages{catalog: catalog, renderer: contracts.NewRenderer(), heads: tables, lang: lang, log: log}, nil
}

func (m messages) in(lang i18n.Language) messages {
	m.lang = lang
	return m
}

func (m messages) head(key headKey) string {
	return m.headIn(m.lang, key)
}

func (m messages) headIn(lang i18n.Language, key headKey) string {
	if head, ok := m.heads[lang][string(key)]; ok {
		return head
	}
	return m.heads[i18n.English][string(key)]
}

func (m messages) say(key string, params map[string]any) string {
	return m.sayIn(m.lang, key, params)
}

func (m messages) sayIn(lang i18n.Language, key string, params map[string]any) string {
	if !m.catalog.Has(key) {
		return m.failed(lang, key, errUndeclaredKey)
	}
	text, err := m.catalog.Message(lang, key, params)
	if err != nil {
		return m.failed(lang, key, err)
	}
	return text
}

func (m messages) failed(lang i18n.Language, key string, err error) string {
	m.log.Warn("message not rendered", "key", key, "err", errorLog(err))
	return m.catalogText(lang, failedKey)
}

func (m messages) notice(lang i18n.Language, notice contracts.Notice) (string, error) {
	if notice.Code == contracts.CodeUnexpected {
		return m.unexpected(lang, notice), nil
	}
	if _, err := m.renderer.Render(lang, notice); err != nil {
		return "", fmt.Errorf("render notice %s: %w", notice.Code.Key(), err)
	}
	if !m.catalog.Has(noticeKey(notice.Code)) {
		return "", fmt.Errorf("render notice %s: %w", notice.Code.Key(), errUndeclaredKey)
	}
	return m.sayIn(lang, noticeKey(notice.Code), noticeParams(lang, notice)), nil
}

func noticeKey(code contracts.Code) string {
	return noticeKeyPrefix + code.Key()
}

func (m messages) noticeText(lang i18n.Language, notice contracts.Notice) string {
	text, err := m.notice(lang, notice)
	if err != nil {
		return m.renderFailed(lang, notice, err)
	}
	return text
}

func (m messages) channelNotice(lang i18n.Language, notice contracts.Notice) (string, error) {
	if m.hideUnexpected(notice) {
		return m.catalogText(lang, failedKey), nil
	}
	return m.notice(lang, notice)
}

func (m messages) hideUnexpected(notice contracts.Notice) bool {
	if notice.Code != contracts.CodeUnexpected {
		return false
	}
	m.log.Warn("the core returned an unexpected notice a channel may not show", "code", notice.Code.Key())
	return true
}

func (m messages) explain(err error, fallback string) string {
	noticed, ok := errors.AsType[contracts.NoticeError](err)
	if !ok {
		m.log.Warn("the core failed without a notice a channel may read", "err", errorLog(err))
		return fallback
	}
	return m.explainNotice(noticed.Notice(), fallback)
}

func (m messages) explainNotice(notice contracts.Notice, fallback string) string {
	if m.hideUnexpected(notice) {
		return fallback
	}
	return m.noticeText(m.lang, notice)
}

func (m messages) renderFailed(lang i18n.Language, notice contracts.Notice, err error) string {
	m.log.Warn("notice not rendered", "code", notice.Code.Key(), "err", errorLog(err))
	return m.catalogText(lang, renderFailedKey)
}

func (m messages) unexpected(lang i18n.Language, notice contracts.Notice) string {
	return m.unexpectedDetail(lang, detailOf(notice))
}

func (m messages) unexpectedDetail(lang i18n.Language, detail string) string {
	intro := m.catalogText(lang, unexpectedKey)
	if detail == "" {
		return intro + "\n" + m.catalogText(lang, noDetailKey)
	}
	return intro + "\n" + codeBlock(detail)
}

func (m messages) catalogText(lang i18n.Language, key string) string {
	text, err := m.catalog.Message(lang, key, nil)
	if err != nil {
		m.log.Error("built-in message missing", "err", err)
		return ""
	}
	return text
}

func (m messages) channelRef(lang i18n.Language, channelID string) string {
	if channelID == "" {
		return m.catalogText(lang, unknownChannelKey)
	}
	return fmt.Sprintf(channelMentionFormat, channelID)
}

func detailOf(notice contracts.Notice) string {
	for _, arg := range notice.Args {
		if arg.Name() == detailArg {
			return fmt.Sprint(arg.Value())
		}
	}
	return ""
}

func codeBlock(detail string) string {
	return "```\n" + clip(neutraliseCode(detail), detailMaxRunes) + "\n```"
}

func neutraliseCode(text string) string {
	return strings.NewReplacer("`", "`"+zeroWidthSpace, "@", "@"+zeroWidthSpace).Replace(text)
}

func neutralise(text string) string {
	return strings.NewReplacer(
		"`", "`"+zeroWidthSpace,
		"@", "@"+zeroWidthSpace,
		`\`, `\\`,
		"*", `\*`,
		"_", `\_`,
		"~", `\~`,
		"|", `\|`,
		"[", `\[`,
		"]", `\]`,
		"(", `\(`,
		")", `\)`,
		"#", `\#`,
		">", `\>`,
	).Replace(text)
}

func noticeParams(lang i18n.Language, notice contracts.Notice) map[string]any {
	params := make(map[string]any, len(notice.Args))
	for _, arg := range notice.Args {
		switch arg.Kind() {
		case contracts.ArgText, contracts.ArgRef:
			params[arg.Name()] = neutralise(fmt.Sprint(arg.Value()))
		case contracts.ArgCount:
			params[arg.Name()] = arg.Value()
		case contracts.ArgList:
			if values, ok := arg.Value().([]string); ok {
				params[arg.Name()] = i18n.Alternatives(lang, neutraliseAll(values))
			}
		}
	}
	return params
}

func neutraliseAll(values []string) []string {
	neutralised := make([]string, len(values))
	for i, value := range values {
		neutralised[i] = neutralise(value)
	}
	return neutralised
}

func (m messages) resolve(lang i18n.Language) i18n.Language {
	if lang == 0 {
		return m.lang
	}
	return lang
}

func withEmoji(emoji, text string) string {
	if emoji == "" {
		return text
	}
	return emoji + " " + text
}
