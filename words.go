package discord

import (
	"fmt"
	"strings"
)

const (
	offWord = "off"

	unknownWordKey = "discord.setting.unknown_word"
)

type settableWord interface {
	fmt.Stringer
	isSet() bool
}

func storedWord(value settableWord) []byte {
	if !value.isSet() {
		return nil
	}
	return []byte(value.String())
}

type wordSetting[Value fmt.Stringer] struct {
	env      string
	known    []Value
	fallback Value
}

func (s wordSetting[Value]) read(raw string, msgs messages) Value {
	word := settingWord(raw)
	if word == "" {
		return s.fallback
	}
	if value, ok := parseWord(word, s.known); ok {
		return value
	}
	msgs.log.Warn("setting holds an unknown word, its default applies", "setting", s.env, "value", raw,
		"detail", msgs.say(unknownWordKey, map[string]any{"Setting": s.env, "Known": s.knownWords(), "Default": s.fallback.String()}))
	return s.fallback
}

func (s wordSetting[Value]) knownWords() string {
	words := make([]string, 0, len(s.known))
	for _, value := range s.known {
		words = append(words, value.String())
	}
	return strings.Join(words, ", ")
}

func settingWord(raw string) string {
	return strings.ToLower(strings.TrimSpace(raw))
}

func parseWord[Value fmt.Stringer](word string, known []Value) (Value, bool) {
	for _, value := range known {
		if value.String() == word {
			return value, true
		}
	}
	var unset Value
	return unset, false
}
