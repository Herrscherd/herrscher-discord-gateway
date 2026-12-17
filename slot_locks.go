package discord

import "sync"

type slotLocks struct {
	mu    sync.Mutex
	locks map[string]*slotLock
}

type slotLock struct {
	mu   sync.Mutex
	refs int
}

func (s *slotLocks) lock(slot string) func() {
	s.mu.Lock()
	if s.locks == nil {
		s.locks = make(map[string]*slotLock)
	}
	held := s.locks[slot]
	if held == nil {
		held = &slotLock{}
		s.locks[slot] = held
	}
	held.refs++
	s.mu.Unlock()
	held.mu.Lock()
	return func() {
		held.mu.Unlock()
		s.release(slot, held)
	}
}

func (s *slotLocks) release(slot string, held *slotLock) {
	s.mu.Lock()
	defer s.mu.Unlock()
	held.refs--
	if held.refs == 0 {
		delete(s.locks, slot)
	}
}
