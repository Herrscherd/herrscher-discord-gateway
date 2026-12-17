package discord

import (
	"slices"
	"sync"
)

type turnBook struct {
	mu       sync.Mutex
	sessions map[string]*sessionTurn
	senders  map[string]*sync.Mutex
	paused   map[string]string
	playbook map[string]bool
}

type pendingTrigger struct {
	ref  msgRef
	who  string
	text string
}

func (p pendingTrigger) announces(who, text string) bool {
	return p.who == who && p.text == text
}

type sessionTurn struct {
	open    bool
	trigger msgRef
	queued  []pendingTrigger
	quiet   bool
	dms     *dmBudget
}

type dmBudget struct {
	sent int
	to   map[string]bool
}

func newTurnBook() *turnBook {
	return &turnBook{sessions: make(map[string]*sessionTurn), senders: make(map[string]*sync.Mutex), paused: make(map[string]string), playbook: make(map[string]bool)}
}

func (b *turnBook) armPlaybook(session string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.playbook[session] = true
}

func (b *turnBook) takePlaybook(session string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	due := b.playbook[session]
	delete(b.playbook, session)
	return due
}

func (b *turnBook) sendLock(session string) func() {
	b.mu.Lock()
	lock := b.senders[session]
	if lock == nil {
		lock = &sync.Mutex{}
		b.senders[session] = lock
	}
	b.mu.Unlock()
	lock.Lock()
	return lock.Unlock
}

func (b *turnBook) queueTrigger(session string, trigger pendingTrigger) {
	if session == "" {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	turn := b.entry(session)
	turn.queued = append(turn.queued, trigger)
}

func (b *turnBook) withdrawTrigger(session string, trigger pendingTrigger) {
	if session == "" {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	turn, found := b.sessions[session]
	if !found {
		return
	}
	if index := slices.IndexFunc(turn.queued, func(queued pendingTrigger) bool { return queued.ref == trigger.ref }); index >= 0 {
		turn.queued = slices.Delete(turn.queued, index, index+1)
	}
	b.prune(session, turn)
}

func (b *turnBook) startTurn(session, who, text string) msgRef {
	if session == "" {
		return msgRef{}
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	turn := b.entry(session)
	turn.open = true
	turn.quiet = false
	turn.trigger = turn.take(who, text)
	turn.resetDMs()
	return turn.trigger
}

func (b *turnBook) silence(session string) bool {
	if session == "" {
		return false
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	turn, found := b.sessions[session]
	if !found || !turn.open {
		return false
	}
	turn.quiet = true
	return true
}

func (b *turnBook) announcePause(key, reason string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if last, known := b.paused[key]; known && last == reason {
		return false
	}
	b.paused[key] = reason
	return true
}

func (b *turnBook) forgetPause(key string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.paused, key)
}

func (b *turnBook) closeTurn(session string) (msgRef, bool) {
	if session == "" {
		return msgRef{}, false
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.paused, session)
	turn, found := b.sessions[session]
	if !found {
		return msgRef{}, false
	}
	trigger, quiet := turn.close()
	b.prune(session, turn)
	return trigger, quiet
}

func (b *turnBook) abandon(session, who, text string) (msgRef, bool) {
	if session == "" {
		return msgRef{}, false
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.paused, session)
	turn, found := b.sessions[session]
	if !found {
		return msgRef{}, false
	}
	if turn.open {
		trigger, _ := turn.close()
		b.prune(session, turn)
		return trigger, true
	}
	ref := turn.take(who, text)
	turn.quiet = false
	b.prune(session, turn)
	return ref, false
}

func (b *turnBook) reserveDM(session, userID string) (*dmBudget, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	turn := b.entry(session)
	if turn.dms == nil {
		turn.dms = &dmBudget{to: make(map[string]bool)}
	}
	budget := turn.dms
	if budget.to[userID] {
		return nil, errDMRecipientLimit
	}
	if budget.sent >= dmTurnLimit {
		return nil, errDMTurnLimit
	}
	budget.to[userID] = true
	budget.sent++
	return budget, nil
}

func (b *turnBook) releaseDM(session, userID string, budget *dmBudget) {
	b.mu.Lock()
	defer b.mu.Unlock()
	turn, found := b.sessions[session]
	if !found || turn.dms != budget || !budget.to[userID] {
		return
	}
	delete(budget.to, userID)
	budget.sent--
	b.prune(session, turn)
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

func (t *sessionTurn) take(who, text string) msgRef {
	index := slices.IndexFunc(t.queued, func(p pendingTrigger) bool { return p.announces(who, text) })
	if index < 0 {
		return msgRef{}
	}
	ref := t.queued[index].ref
	t.queued = t.queued[index+1:]
	return ref
}

func (t *sessionTurn) close() (msgRef, bool) {
	trigger, quiet := t.trigger, t.quiet
	t.open, t.trigger, t.quiet = false, msgRef{}, false
	t.resetDMs()
	return trigger, quiet
}

func (t *sessionTurn) idle() bool {
	return !t.open && !t.quiet && len(t.queued) == 0 && (t.dms == nil || t.dms.sent == 0)
}

func (t *sessionTurn) resetDMs() {
	t.dms = nil
}
