package discord

import "strconv"

type channelMode uint8

const (
	normalMode channelMode = iota + 1
	supportMode
	ambientMode
	offMode
)

func channelModes() []channelMode {
	return []channelMode{normalMode, supportMode, ambientMode, offMode}
}

func (m channelMode) String() string {
	switch m {
	case normalMode:
		return "normal"
	case supportMode:
		return "support"
	case ambientMode:
		return "ambient"
	case offMode:
		return offWord
	}
	return strconv.Itoa(int(m))
}

func (m channelMode) isSet() bool { return m != 0 }

func (m channelMode) MarshalText() ([]byte, error) { return []byte(m.String()), nil }

func (m *channelMode) UnmarshalText(text []byte) error {
	*m, _ = parseWord(string(text), channelModes())
	return nil
}
