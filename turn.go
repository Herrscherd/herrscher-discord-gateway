package discord

import "sync"

type turnState struct {
	mu       sync.Mutex
	quiet    bool
	speakers map[string]bool
}

func (t *turnState) speak(author string) {
	if author == "" {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.speakers == nil {
		t.speakers = make(map[string]bool)
	}
	t.speakers[author] = true
}

func (t *turnState) speaks(author string) bool {
	if author == "" {
		return false
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.speakers[author]
}

func (t *turnState) silence() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.quiet = true
}

func (t *turnState) silenced() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.quiet
}

func (t *turnState) reset() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.quiet = false
	t.speakers = nil
}
