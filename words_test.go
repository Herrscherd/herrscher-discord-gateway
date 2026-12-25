package discord

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"testing"
)

func TestBotsSettingReadsEachWord(t *testing.T) {
	for word, want := range map[string]botPolicy{"None": botsNone, "MENTIONS": botsMentions, "all": botsAll, "some": botsNone, "": botsNone} {
		if got := botsSetting(word); got != want {
			t.Errorf("botsSetting(%q) = %q, want %q", word, got, want)
		}
	}
}

func TestBindStoreReadsAnUnknownWordAsUnset(t *testing.T) {
	path := filepath.Join(t.TempDir(), "router.json")
	stored := `{"channels":{"c1":"ch-c1"},"levels":{"c1":"loud"},"modes":{"c1":"loud"}}`
	requireNoError(t, os.WriteFile(path, []byte(stored), 0o600))

	s := newBindStore(path, testLog())
	if s.Session("c1") != "ch-c1" || s.Level("c1").isSet() || s.Mode("c1").isSet() {
		t.Fatalf("session = %q, level = %q, mode = %q, want an unknown word unset and the rest readable", s.Session("c1"), s.Level("c1"), s.Mode("c1"))
	}
}

func TestBindStoreSavesAnUnknownWordAsEmpty(t *testing.T) {
	path := filepath.Join(t.TempDir(), "router.json")
	stored := `{"levels":{"c1":"loud"},"modes":{"c1":"loud"}}`
	requireNoError(t, os.WriteFile(path, []byte(stored), 0o600))

	s := newBindStore(path, testLog())
	requireNoError(t, s.SetLevel("c2", levelQuiet))
	saved := readSavedWords(t, path)
	if want := map[string]string{"c1": "", "c2": "quiet"}; !maps.Equal(saved.Levels, want) {
		t.Errorf("saved levels = %v, want %v", saved.Levels, want)
	}
	if want := map[string]string{"c1": ""}; !maps.Equal(saved.Modes, want) {
		t.Errorf("saved modes = %v, want %v", saved.Modes, want)
	}
}

func TestBindStoreKeepsModesAndLevelsAsWords(t *testing.T) {
	path := filepath.Join(t.TempDir(), "router.json")
	stored := `{"levels":{"c1":"full"},"modes":{"c1":"support","c3":"off","c4":"ambient","c5":"normal"}}`
	requireNoError(t, os.WriteFile(path, []byte(stored), 0o600))

	s := newBindStore(path, testLog())
	for channel, want := range map[string]channelMode{"c1": supportMode, "c3": offMode, "c4": ambientMode, "c5": normalMode} {
		if got := s.Mode(channel); got != want {
			t.Errorf("mode(%s) = %q, want %q", channel, got, want)
		}
	}

	requireNoError(t, s.SetLevel("c3", levelQuiet))
	saved := readSavedWords(t, path)
	if want := map[string]string{"c1": "full", "c3": "quiet"}; !maps.Equal(saved.Levels, want) {
		t.Errorf("saved levels = %v, want %v", saved.Levels, want)
	}
	if want := map[string]string{"c1": "support", "c3": "off", "c4": "ambient", "c5": "normal"}; !maps.Equal(saved.Modes, want) {
		t.Errorf("saved modes = %v, want %v", saved.Modes, want)
	}
}

type savedWords struct {
	Levels map[string]string `json:"levels"`
	Modes  map[string]string `json:"modes"`
}

func readSavedWords(t *testing.T, path string) savedWords {
	t.Helper()
	data, err := os.ReadFile(path)
	requireNoError(t, err)
	var saved savedWords
	requireNoError(t, json.Unmarshal(data, &saved))
	return saved
}
