package discord

import (
	"context"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/gateway"
)

type liveDirectory struct {
	*fakeCtrl

	voices *[]gateway.AgentVoice
}

func (d liveDirectory) AgentVoices(string) []gateway.AgentVoice { return *d.voices }

func TestChannelAddedToTheDirectoryAfterStartIsAnsweredWithoutRestart(t *testing.T) {
	voices := []gateway.AgentVoice{{Agent: "bob", Reply: gateway.ReplyInChannels, Channels: []string{"c1"}}}
	fake := newFakeCtrl()
	fake.repos = []gateway.RepoRef{{Name: "herrscher", Local: true}}
	ctrl := liveDirectory{fakeCtrl: fake, voices: &voices}
	cfg := routerConfig{
		appID:           "app1",
		agent:           "persona",
		voices:          newVoiceBots(nil),
		contextMessages: 0,
		access:          accessSettings{users: newIDSet("*")},
		address:         defaultAddress("app1"),
		scope:           defaultScope(),
	}
	r := newRouter(func() gateway.SessionControl { return ctrl }, &fakeClient{}, emptyBindStore(t),
		newSinks(testWiring(&fakeRender{}), staticLevels(levelSilent)), testMessages(), testLog(), cfg)
	rememberProject(t, r.binds, "c1")

	other := guildPing("u1", "plain message in a channel not yet listed", false)
	other.ChannelID = "c2"
	r.onAgentMessage(context.Background(), "bob", other, true)
	if len(fake.created) != 0 {
		t.Fatalf("created = %+v, want no answer before c2 is listed", fake.created)
	}

	voices[0].Channels = []string{"c1", "c2"}
	r.onAgentMessage(context.Background(), "bob", other, true)
	if len(fake.created) != 1 || fake.created[0].Agent != "bob" {
		t.Fatalf("created = %+v, want bob to answer c2 once it is listed, without a restart", fake.created)
	}
}
