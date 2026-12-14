package discord

import (
	"strings"
	"unicode"
)

func isThreadWord(tok string) bool {
	switch tok {
	case "thread", "fil", "privé", "prive":
		return true
	}
	return false
}

func wantsThread(text string) bool {
	for tok := range tokenSet(text) {
		if isThreadWord(tok) {
			return true
		}
	}
	return false
}

func tokenSet(text string) map[string]bool {
	out := make(map[string]bool)
	for _, tok := range strings.FieldsFunc(strings.ToLower(text), func(char rune) bool {
		switch char {
		case '-', '_', '.', '/':
			return false
		}
		return !unicode.IsLetter(char) && !unicode.IsDigit(char)
	}) {
		out[tok] = true
	}
	return out
}

const threadNameMax = 100

func outsideAngles(text string) string {
	var kept []rune
	depth := 0
	for _, char := range text {
		switch {
		case char == '<':
			depth++
		case char == '>' && depth > 0:
			depth--
		case depth == 0:
			kept = append(kept, char)
		}
	}
	return string(kept)
}

func threadName(texts messages, text string) string {
	name := strings.Join(strings.Fields(outsideAngles(text)), " ")
	if r := []rune(name); len(r) > threadNameMax {
		name = strings.TrimSpace(string(r[:threadNameMax-1])) + "…"
	}
	if name == "" {
		return texts.say("discord.thread.untitled", nil)
	}
	return name
}
