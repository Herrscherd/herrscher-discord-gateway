package discord

import "slices"

type roomSessions struct {
	nameOf          func(incarnation string) string
	incarnationOf   func(session string) string
	boundTo         func(conv string) []string
	rememberProject func(conv, project string) (bool, error)
}

func (r roomSessions) speaking(conv, incarnation string) string {
	if session := r.nameOf(incarnation); session != "" {
		return session
	}
	bound := r.boundTo(conv)
	if len(bound) != 1 {
		return ""
	}
	return bound[0]
}

func (r roomSessions) current(conv, incarnation string) (string, bool) {
	session := r.nameOf(incarnation)
	if session == "" || incarnation == "" {
		return "", false
	}
	return session, slices.Contains(r.boundTo(conv), session) && r.incarnationOf(session) == incarnation
}
