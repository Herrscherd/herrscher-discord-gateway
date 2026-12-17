package discord

import (
	"sync"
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
	counter := 0
	for range holders {
		wg.Go(func() {
			unlock := locks.lock("slot-a")
			counter++
			unlock()
		})
	}
	wg.Wait()

	if counter != holders {
		t.Fatalf("counter = %d, want %d increments under the slot lock", counter, holders)
	}
	if got := len(locks.locks); got != 0 {
		t.Fatalf("slots after all holders = %d, want the map emptied", got)
	}
}
