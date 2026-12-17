package discord

import (
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
)

func TestSendLockIsDroppedOnceNoSenderHoldsTheSession(t *testing.T) {
	book := newTurnBook()
	for _, session := range []string{"s1", "s2", "s3"} {
		unlock := book.sendLock(session)
		unlock()
	}

	if got := len(book.senders.locks); got != 0 {
		t.Fatalf("send locks after every sender released = %d, want none kept for ever", got)
	}
}

func TestSendLockStaysRegisteredWhileASenderHoldsIt(t *testing.T) {
	book := newTurnBook()
	unlock := book.sendLock("s1")
	if got := len(book.senders.locks); got != 1 {
		t.Fatalf("send locks while held = %d, want the held session tracked", got)
	}
	unlock()
	if got := len(book.senders.locks); got != 0 {
		t.Fatalf("send locks after release = %d, want the session dropped", got)
	}
}

func TestSendLockSerializesTheSendersOfOneSession(t *testing.T) {
	book := newTurnBook()
	const senders = 50
	var wg sync.WaitGroup
	var inside, overlaps atomic.Int32
	for range senders {
		wg.Go(func() {
			unlock := book.sendLock("s1")
			if inside.Add(1) > 1 {
				overlaps.Add(1)
			}
			runtime.Gosched()
			inside.Add(-1)
			unlock()
		})
	}
	wg.Wait()

	if got := overlaps.Load(); got != 0 {
		t.Fatalf("senders of one session inside at the same time = %d overlaps, want none", got)
	}
}
