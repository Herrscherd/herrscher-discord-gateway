package discord

import "strconv"

const (
	verbositySettingKey = "verbosity"
	verbositySettingEnv = "DISCORD_VERBOSITY"
)

type verbosity uint8

const (
	levelSilent verbosity = iota + 1
	levelQuiet
	levelActions
	levelFull

	defaultLevel = levelSilent
)

func verbosities() []verbosity {
	return []verbosity{levelSilent, levelQuiet, levelActions, levelFull}
}

func (v verbosity) String() string {
	switch v {
	case levelSilent:
		return "silent"
	case levelQuiet:
		return "quiet"
	case levelActions:
		return "actions"
	case levelFull:
		return "full"
	}
	return strconv.Itoa(int(v))
}

func (v verbosity) isSet() bool { return v != 0 }

func (v verbosity) rendersProgress() bool { return v != levelSilent }

func (v verbosity) MarshalText() ([]byte, error) { return storedWord(v), nil }

func (v *verbosity) UnmarshalText(text []byte) error {
	*v, _ = parseWord(string(text), verbosities())
	return nil
}

func verbositySetting() wordSetting[verbosity] {
	return wordSetting[verbosity]{env: verbositySettingEnv, known: verbosities(), fallback: defaultLevel}
}
