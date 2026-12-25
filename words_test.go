package discord

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
)

type settingRead[Value fmt.Stringer] struct {
	raw  string
	want Value
}

func TestWordSettingsReadEachWord(t *testing.T) {
	t.Run("bots", func(t *testing.T) {
		assertReadQuietly(t, botsSetting(), []settingRead[botPolicy]{
			{"", botsNone}, {"  ", botsNone}, {"None", botsNone}, {"MENTIONS", botsMentions}, {" all ", botsAll},
		})
	})
	t.Run("verbosity", func(t *testing.T) {
		assertReadQuietly(t, verbositySetting(), []settingRead[verbosity]{
			{"", levelSilent}, {"silent", levelSilent}, {"quiet", levelQuiet}, {"actions", levelActions}, {" FULL ", levelFull},
		})
	})
	t.Run("banner", func(t *testing.T) {
		assertReadQuietly(t, bannerSetting(), []settingRead[bannerStyle]{
			{"", bannerShort}, {"short", bannerShort}, {" Full ", bannerFull}, {"off", bannerOff},
		})
	})
}

func assertReadQuietly[Value interface {
	comparable
	fmt.Stringer
}](t *testing.T, setting wordSetting[Value], reads []settingRead[Value]) {
	t.Helper()
	for _, tc := range reads {
		var logs bytes.Buffer
		if got := setting.read(tc.raw, messagesLoggedTo(&logs)); got != tc.want {
			t.Errorf("%s read from %q = %q, want %q", setting.env, tc.raw, got, tc.want)
		}
		if logs.Len() != 0 {
			t.Errorf("%s read from %q logged %q, want nothing", setting.env, tc.raw, logs.String())
		}
	}
}

func messagesLoggedTo(logs *bytes.Buffer) messages {
	msgs := testMessages()
	msgs.log = bufferLog(logs)
	return msgs
}

func TestWordSettingsWarnOnAnUnknownWord(t *testing.T) {
	t.Run("bots", func(t *testing.T) {
		assertReadWarns(t, botsSetting(), botsNone, "DISCORD_ALLOW_BOTS accepts only none, mentions, all. The gateway uses none")
	})
	t.Run("verbosity", func(t *testing.T) {
		assertReadWarns(t, verbositySetting(), levelSilent, "DISCORD_VERBOSITY accepts only silent, quiet, actions, full. The gateway uses silent")
	})
	t.Run("banner", func(t *testing.T) {
		assertReadWarns(t, bannerSetting(), bannerShort, "DISCORD_BANNER accepts only short, full, off. The gateway uses short")
	})
}

func assertReadWarns[Value interface {
	comparable
	fmt.Stringer
}](t *testing.T, setting wordSetting[Value], want Value, detail string) {
	t.Helper()
	var logs bytes.Buffer
	if got := setting.read("loud", messagesLoggedTo(&logs)); got != want {
		t.Errorf("%s read from an unknown word = %q, want %q", setting.env, got, want)
	}
	for _, part := range []string{"level=WARN", "setting=" + setting.env, "value=loud", detail} {
		if !strings.Contains(logs.String(), part) {
			t.Errorf("warning = %q, want %q in it", logs.String(), part)
		}
	}
}

func TestUnknownWordWarningFollowsTheOperatorLanguage(t *testing.T) {
	var logs bytes.Buffer
	verbositySetting().read("loud", messagesLoggedTo(&logs).in(i18n.French))
	if want := "DISCORD_VERBOSITY n'accepte que silent, quiet, actions, full."; !strings.Contains(logs.String(), want) {
		t.Errorf("warning = %q, want %q in it", logs.String(), want)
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
