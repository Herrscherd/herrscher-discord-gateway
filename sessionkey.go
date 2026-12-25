package discord

import (
	"fmt"
	"hash/fnv"
	"strings"
)

type chatKind uint8

const (
	chatDM chatKind = iota + 1
	chatThread
	chatChannel
)

type sessionScope struct {
	groupPerUser  bool
	threadPerUser bool
}

func defaultScope() sessionScope { return sessionScope{groupPerUser: true} }

func (s sessionScope) isolatesUser(kind chatKind) bool {
	switch kind {
	case chatDM:
		return false
	case chatThread:
		return s.threadPerUser
	case chatChannel:
	}
	return s.groupPerUser
}

func (s sessionScope) multiUser(kind chatKind) bool {
	if kind == chatDM {
		return false
	}
	return !s.isolatesUser(kind)
}

func (s sessionScope) slot(kind chatKind, conv, user string) string {
	if conv == "" {
		return ""
	}
	if s.isolatesUser(kind) && user != "" {
		return conv + ":" + user
	}
	return conv
}

func convOfSlot(slot string) string {
	conv, _, _ := strings.Cut(slot, ":")
	return conv
}

func sessionNameFor(slot string) string {
	if !snowflakeSlot(slot) {
		return hashedSessionName(slot)
	}
	name := "ch-" + sessionBody(slot)
	if len(name) <= sessionNameMax {
		return name
	}
	return hashedSessionName(slot)
}

func hashedSessionName(slot string) string {
	sum := fnv.New64a()
	_, _ = sum.Write([]byte(slot))
	return fmt.Sprintf("%s%0*x", sessionHashPrefix, sessionHashDigits, sum.Sum64())
}

func snowflakeSlot(slot string) bool {
	conv, user, hasUser := strings.Cut(slot, ":")
	channel, _, _ := strings.Cut(conv, voiceSeparator)
	return isSnowflake(channel) && (!hasUser || isSnowflake(user))
}

func isSnowflake(id string) bool {
	return id != "" && strings.IndexFunc(id, func(r rune) bool { return r < '0' || r > '9' }) < 0
}

func sessionBody(slot string) string {
	conv, user, hasUser := strings.Cut(slot, ":")
	channel, agent, voiced := strings.Cut(conv, voiceSeparator)
	body := channel
	if hasUser {
		body += "-" + user
	}
	if voiced {
		body += sessionVoiceMarker + agent
	}
	return body
}
