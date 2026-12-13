package discord

import "sync"

type turnBook struct {
	mu       sync.Mutex
	sessions map[string]*sessionTurn
}

type sessionTurn struct {
	trigger msgRef
	quiet   bool
}

func newTurnBook() *turnBook {
	return &turnBook{sessions: make(map[string]*sessionTurn)}
}

func (b *turnBook) markTrigger(session string, trigger msgRef) {
	if session == "" {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.entry(session).trigger = trigger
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
	delete(b.sessions, session)
	return turn.trigger, turn.quiet
}

func (b *turnBook) entry(session string) *sessionTurn {
	turn := b.sessions[session]
	if turn == nil {
		turn = &sessionTurn{}
		b.sessions[session] = turn
	}
	return turn
}
