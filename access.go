package discord

import (
	"log/slog"
	"strconv"
	"sync"
)

const (
	botsSettingKey = "allow_bots"
	botsSettingEnv = "DISCORD_ALLOW_BOTS"
)

type botPolicy uint8

const (
	botsNone botPolicy = iota + 1
	botsMentions
	botsAll
)

func botPolicies() []botPolicy {
	return []botPolicy{botsNone, botsMentions, botsAll}
}

func (b botPolicy) String() string {
	switch b {
	case botsNone:
		return "none"
	case botsMentions:
		return "mentions"
	case botsAll:
		return "all"
	}
	return strconv.Itoa(int(b))
}

func (b botPolicy) admits(mentioned bool) bool {
	switch b {
	case botsAll:
		return true
	case botsMentions:
		return mentioned
	case botsNone:
	}
	return false
}

func botsSetting() wordSetting[botPolicy] {
	return wordSetting[botPolicy]{env: botsSettingEnv, known: botPolicies(), fallback: botsNone}
}

type accessPolicy struct {
	log      *slog.Logger
	owner    string
	selfID   string
	voices   *voiceBots
	users    idSet
	roles    idSet
	channels idSet
	ignored  idSet
	allowAll bool
	bots     botPolicy

	warn sync.Once
}

func (p *accessPolicy) configured() bool {
	return p.owner != "" || !p.users.empty() || !p.roles.empty() || !p.channels.empty() || p.allowAll
}

func (p *accessPolicy) permits(msg messageCreate, parent string, mentioned bool) bool {
	if p.owns(msg.Author.ID) {
		return false
	}
	if msg.Author.Bot && !p.bots.admits(mentioned) {
		return false
	}
	if p.ignored.matches(msg.ChannelID, parent) {
		return false
	}
	if !p.channels.empty() && !p.channels.matches(msg.ChannelID, parent) {
		return false
	}
	return p.authorizes(msg)
}

func (p *accessPolicy) owns(userID string) bool {
	if userID == "" {
		return false
	}
	return userID == p.selfID || p.voices.owns(userID)
}

func (p *accessPolicy) authorizes(msg messageCreate) bool {
	if p.owner != "" && msg.Author.ID == p.owner {
		return true
	}
	if p.users.matches(msg.Author.ID) {
		return true
	}
	if !p.roles.empty() && !msg.direct() && p.roles.matches(msg.roleIDs()...) {
		return true
	}
	if p.openToEveryone() {
		return true
	}
	p.warnUnconfigured()
	return false
}

func (p *accessPolicy) openToEveryone() bool {
	if p.allowAll || p.users.wildcard() {
		return true
	}
	return p.users.empty() && p.roles.empty() && p.owner == "" && !p.channels.empty()
}

func (p *accessPolicy) warnUnconfigured() {
	if p.configured() {
		return
	}
	p.warn.Do(func() {
		p.log.Warn("nobody is authorized, so every message is ignored; set DISCORD_USER_ID, DISCORD_ALLOWED_USERS, DISCORD_ALLOWED_ROLES or DISCORD_ALLOWED_CHANNELS")
	})
}
