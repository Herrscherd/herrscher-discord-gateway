package discord

import (
	"context"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
)

type choiceRefusedByHostError struct{ name string }

func (e choiceRefusedByHostError) Error() string {
	return `session "` + e.name + `" did not take this choice`
}

func (e choiceRefusedByHostError) Notice() contracts.Notice {
	return contracts.Notice{Code: contracts.CodeChoiceRefused, Args: []contracts.Arg{contracts.Text("Name", e.name)}}
}

func TestAButtonPickRefusedWithANoticeIsShownLocalisedNotAsHostText(t *testing.T) {
	r, ctrl, _ := newTestRouter(t)
	ctrl.live["ch-c1"] = true
	ctrl.sessions = []contracts.SessionInfo{{Name: "demo", ChannelID: "c1", Language: i18n.French}}
	ctrl.dispatchErr = choiceRefusedByHostError{name: "demo"}
	requireNoError(t, r.binds.Bind("c1", "ch-c1"))
	msg := r.onChoicePick(context.Background(), "c1", "u7", true, "yes")
	if want := "la session « demo » n'a pas pris ce choix"; msg != want {
		t.Fatalf("refused button pick = %q, want %q", msg, want)
	}
}
