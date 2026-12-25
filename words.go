package discord

import "fmt"

const offWord = "off"

func parseWord[Value fmt.Stringer](word string, known []Value) (Value, bool) {
	for _, value := range known {
		if value.String() == word {
			return value, true
		}
	}
	var unset Value
	return unset, false
}
