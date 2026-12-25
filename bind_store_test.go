package discord

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func emptyBindStore(t *testing.T) *bindStore {
	t.Helper()
	return newBindStore(filepath.Join(t.TempDir(), "router.json"), testLog())
}

func bindStoreInMode(t *testing.T, mode channelMode) *bindStore {
	t.Helper()
	path := filepath.Join(t.TempDir(), "router.json")
	edited, err := json.Marshal(map[string]map[string]string{"modes": {"c1": mode.String()}})
	requireNoError(t, err)
	requireNoError(t, os.WriteFile(path, edited, privateFileMode))
	return newBindStore(path, testLog())
}

func ambientOrNormal(ambient bool) channelMode {
	if ambient {
		return ambientMode
	}
	return normalMode
}

func rememberProject(t *testing.T, binds *bindStore, channel string) {
	t.Helper()
	_, err := binds.RememberProject(channel, "herrscher")
	requireNoError(t, err)
}
