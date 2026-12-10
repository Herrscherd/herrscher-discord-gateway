package discord

import (
	"log/slog"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
)

func TestEveryContractCodeHasADiscordRendering(t *testing.T) {
	msgs, err := newMessages(i18n.English, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	for _, code := range contracts.Codes() {
		if code == contracts.CodeUnexpected {
			continue
		}
		key := "discord.notice." + code.Key()
		if !msgs.catalog.Has(key) {
			t.Errorf("code %q has no discord catalog entry %q", code.Key(), key)
		}
		if _, ok := msgs.noticeIn(i18n.English, contracts.Notice{Code: code}); !ok {
			t.Errorf("code %q is not mapped to a discord catalog entry", code.Key())
		}
	}
}

func TestConnectorNoticeEscapesMarkdown(t *testing.T) {
	text := "*gras* _italique_ `code` @everyone [lien](x) ~~barre~~ |"
	notice := contracts.Notice{Code: contracts.CodeConnectorNotice, Args: []contracts.Arg{contracts.Text("Text", text)}}
	for _, lang := range []i18n.Language{i18n.English, i18n.French} {
		got := renderNoticeText(t, lang, notice)
		for _, raw := range []string{"*gras*", "_italique_", "[lien](x)", "~~barre~~"} {
			if strings.Contains(got, raw) {
				t.Errorf("%v: connector text %q kept Markdown %q unescaped in %q", lang, text, raw, got)
			}
		}
		if strings.Contains(got, "@everyone") {
			t.Errorf("%v: connector text kept @everyone mention live in %q", lang, got)
		}
		if got != neutralise(text) {
			t.Errorf("%v: connector text = %q, want %q", lang, got, neutralise(text))
		}
	}
}
