package discord

import (
	"bytes"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
)

const (
	noticeKeyPrefix = "discord.notice."
	frenchFallback  = "message missing in language"
)

func TestEveryNoticeCodeHasItsFrenchText(t *testing.T) {
	var logs bytes.Buffer
	catalog, err := i18n.NewCatalog(bufferLog(&logs), localeRoot{})
	if err != nil {
		t.Fatal(err)
	}
	for _, code := range contracts.Codes() {
		key := noticeKeyPrefix + code.Key()
		if code == contracts.CodeUnexpected {
			key = unexpectedKey
		}
		logs.Reset()
		if rendered, err := catalog.Message(i18n.French, key, nil); rendered == key || strings.Contains(logs.String(), frenchFallback) {
			t.Errorf("notice code %s has no french text %s (%v)", code.Key(), key, err)
		}
	}
}
