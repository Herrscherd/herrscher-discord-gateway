package discord

import (
	"slices"
	"sync"
)

type turnBook struct {
	mu       sync.Mutex
	sessions map[string]*sessionTurn
}

type sessionTurn struct {
	trigger msgRef
	queued  []msgRef
	quiet   bool
	dmSent  int
	dmTo    map[string]bool
}

func newTurnBook() *turnBook {
	return &turnBook{sessions: make(map[string]*sessionTurn)}
}

func (b *turnBook) queueTrigger(session string, trigger msgRef) {
	if session == "" {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	turn := b.entry(session)
	turn.queued = append(turn.queued, trigger)
}

func (b *turnBook) withdrawTrigger(session string, trigger msgRef) {
	if session == "" {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	turn, found := b.sessions[session]
	if !found {
		return
	}
	if index := slices.Index(turn.queued, trigger); index >= 0 {
		turn.queued = slices.Delete(turn.queued, index, index+1)
	}
	b.prune(session, turn)
}

func (b *turnBook) startTurn(session string) {
	if session == "" {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	turn := b.entry(session)
	turn.trigger = msgRef{}
	if len(turn.queued) > 0 {
		turn.trigger = turn.queued[0]
		turn.queued = turn.queued[1:]
	}
	turn.resetDMs()
	b.prune(session, turn)
}

func (b *turnBook) silence(session string) {
	if session == "" {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.entry(session).quiet = true
}

func (b *turnBook) closeTurn(session string) (msgRef, bool) {
	if session == "" {
		return msgRef{}, false
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	turn, found := b.sessions[session]
	if !found {
		return msgRef{}, false
	}
	trigger, quiet := turn.trigger, turn.quiet
	turn.trigger, turn.quiet = msgRef{}, false
	turn.resetDMs()
	b.prune(session, turn)
	return trigger, quiet
}

func (b *turnBook) reserveDM(session, userID string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	turn := b.entry(session)
	if turn.dmTo[userID] {
		return errDMRecipientLimit
	}
	if turn.dmSent >= dmTurnLimit {
		return errDMTurnLimit
	}
	if turn.dmTo == nil {
		turn.dmTo = make(map[string]bool)
	}
	turn.dmTo[userID] = true
	turn.dmSent++
	return nil
}

func (b *turnBook) entry(session string) *sessionTurn {
	turn := b.sessions[session]
	if turn == nil {
		turn = &sessionTurn{}
		b.sessions[session] = turn
	}
	return turn
}

func (b *turnBook) prune(session string, turn *sessionTurn) {
	if turn.idle() {
		delete(b.sessions, session)
	}
}

func (t *sessionTurn) idle() bool {
	return t.trigger == (msgRef{}) && !t.quiet && len(t.queued) == 0 && t.dmSent == 0
}

func (t *sessionTurn) resetDMs() {
	t.dmSent = 0
	t.dmTo = nil
}
