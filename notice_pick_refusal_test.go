package discord

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
)

func TestPickRefusalNoticesRenderInTheirLanguage(t *testing.T) {
	cases := []struct {
		name   string
		notice contracts.Notice
		want   map[i18n.Language]string
	}{
		{
			name:   "request not waiting",
			notice: contracts.Notice{Code: contracts.CodeRequestNotWaiting, Args: []contracts.Arg{contracts.Text("Request", "abc123")}},
			want: map[i18n.Language]string{
				i18n.English: `no request "abc123" is waiting: it may have been answered, or timed out`,
				i18n.French:  "aucune demande « abc123 » n'attend de réponse : elle a peut-être déjà reçu une réponse, ou le délai est passé",
			},
		},
		{
			name:   "choice refused",
			notice: contracts.Notice{Code: contracts.CodeChoiceRefused, Args: []contracts.Arg{contracts.Text("Name", "revue")}},
			want: map[i18n.Language]string{
				i18n.English: "session revue did not take this choice",
				i18n.French:  "la session revue n'a pas pris ce choix",
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			for lang, want := range tc.want {
				if got := renderNoticeText(t, lang, tc.notice); got != want {
					t.Fatalf("%v = %q, want %q", lang, got, want)
				}
			}
		})
	}
}
