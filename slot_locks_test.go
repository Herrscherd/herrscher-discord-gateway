package discord

import (
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
)

func TestSlotLockMapIsEmptyOnceNoOneHoldsTheSlot(t *testing.T) {
	var locks slotLocks

	unlock := locks.lock("slot-a")
	if got := len(locks.locks); got != 1 {
		t.Fatalf("held slots = %d, want the held slot tracked", got)
	}
	unlock()

	if got := len(locks.locks); got != 0 {
		t.Fatalf("slots after release = %d, want the map emptied", got)
	}
}

func TestSlotLockSerializesConcurrentHoldersAndEmptiesTheMap(t *testing.T) {
	var locks slotLocks
	const holders = 50
	var wg sync.WaitGroup
	var occupants, overlaps atomic.Int32
	for range holders {
		wg.Go(func() {
			unlock := locks.lock("slot-a")
			if occupants.Add(1) > 1 {
				overlaps.Add(1)
			}
			runtime.Gosched()
			occupants.Add(-1)
			unlock()
		})
	}
	wg.Wait()

	if got := overlaps.Load(); got != 0 {
		t.Fatalf("holders inside the slot at the same time = %d overlaps, want none", got)
	}
	if got := len(locks.locks); got != 0 {
		t.Fatalf("slots after all holders = %d, want the map emptied", got)
	}
}
