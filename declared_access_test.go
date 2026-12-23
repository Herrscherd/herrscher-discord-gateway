package discord

import (
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestEveryGatewayCommandDeclaresTheConnectionAndLevelItReaches(t *testing.T) {
	want := map[string]contracts.Access{
		"channel read":     {Resource: contracts.ResourceConnection, Level: contracts.LevelRead},
		"channel post":     {Resource: contracts.ResourceConnection, Level: contracts.LevelSend},
		"user dm":          {Resource: contracts.ResourceConnection, Level: contracts.LevelSend},
		"turn quiet":       {Resource: contracts.ResourceConnection, Level: contracts.LevelWrite},
		"message reply":    {Resource: contracts.ResourceConnection, Level: contracts.LevelSend},
		"message react":    {Resource: contracts.ResourceConnection, Level: contracts.LevelWrite},
		"message unreact":  {Resource: contracts.ResourceConnection, Level: contracts.LevelWrite},
		"message edit":     {Resource: contracts.ResourceConnection, Level: contracts.LevelWrite},
		"message delete":   {Resource: contracts.ResourceConnection, Level: contracts.LevelWrite},
		"thread list":      {Resource: contracts.ResourceConnection, Level: contracts.LevelRead},
		"thread archive":   {Resource: contracts.ResourceConnection, Level: contracts.LevelWrite},
		"thread unarchive": {Resource: contracts.ResourceConnection, Level: contracts.LevelWrite},
		"pins":             {Resource: contracts.ResourceConnection, Level: contracts.LevelRead},
		"pin":              {Resource: contracts.ResourceConnection, Level: contracts.LevelWrite},
		"unpin":            {Resource: contracts.ResourceConnection, Level: contracts.LevelWrite},
	}
	specs := mountOf(t, &Gateway{deletes: true}).Specs()
	if len(specs) != len(want) {
		t.Fatalf("the gateway declares %d commands, want %d", len(specs), len(want))
	}
	for _, spec := range specs {
		path := strings.Join(spec.Path[1:], " ")
		if spec.Access == nil || *spec.Access != want[path] {
			t.Errorf("command %q declares %+v, want %+v", path, spec.Access, want[path])
		}
	}
}
