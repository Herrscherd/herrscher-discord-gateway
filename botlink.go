package discord

import (
	"slices"
	"sync"
	"time"
)

const maxLinkEvents = 20

type linkEventKind uint8

const (
	linkConnected linkEventKind = iota + 1
	linkReconnected
	linkClosed
)

type linkEvent struct {
	at    time.Time
	kind  linkEventKind
	after time.Duration
}

type botLink struct {
	mu          sync.Mutex
	now         func() time.Time
	connectedAt time.Time
	lostAt      time.Time
	beatAt      time.Time
	latency     time.Duration
	events      []linkEvent
}

type linkState struct {
	ConnectedAt time.Time
	Latency     time.Duration
	Events      []linkEvent
}

func newBotLink() *botLink {
	return &botLink{now: time.Now}
}

func (l *botLink) ready() {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	event := linkEvent{at: now, kind: linkConnected}
	if !l.lostAt.IsZero() {
		event = linkEvent{at: now, kind: linkReconnected, after: now.Sub(l.lostAt)}
	}
	l.lostAt = time.Time{}
	l.connectedAt = now
	l.push(event)
}

func (l *botLink) down() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.connectedAt.IsZero() {
		l.lostAt = l.now()
	}
	l.connectedAt = time.Time{}
}

func (l *botLink) closedForGood() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.connectedAt = time.Time{}
	l.push(linkEvent{at: l.now(), kind: linkClosed})
}

func (l *botLink) beat() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.beatAt = l.now()
}

func (l *botLink) acked() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.beatAt.IsZero() {
		return
	}
	l.latency = l.now().Sub(l.beatAt)
}

func (l *botLink) state() linkState {
	l.mu.Lock()
	defer l.mu.Unlock()
	return linkState{ConnectedAt: l.connectedAt, Latency: l.latency, Events: slices.Clone(l.events)}
}

func (l *botLink) push(event linkEvent) {
	l.events = append(l.events, event)
	if excess := len(l.events) - maxLinkEvents; excess > 0 {
		l.events = slices.Clone(l.events[excess:])
	}
}
