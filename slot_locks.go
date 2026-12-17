package discord

import "sync"

type slotLocks struct {
	mu    sync.Mutex
	locks map[string]*sync.Mutex
}

func (s *slotLocks) lock(slot string) func() {
	s.mu.Lock()
	if s.locks == nil {
		s.locks = make(map[string]*sync.Mutex)
	}
	held := s.locks[slot]
	if held == nil {
		held = &sync.Mutex{}
		s.locks[slot] = held
	}
	s.mu.Unlock()
	held.Lock()
	return held.Unlock
}
