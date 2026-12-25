package discord

import "fmt"

const offWord = "off"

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

func parseWord[Value fmt.Stringer](word string, known []Value) (Value, bool) {
	for _, value := range known {
		if value.String() == word {
			return value, true
		}
	}
	var unset Value
	return unset, false
}
