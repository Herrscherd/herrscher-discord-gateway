package discord

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestMemberCacheAsksDiscordOncePerMemberWithinTheTTL(t *testing.T) {
	source := &fakeMembers{roles: []string{"r1"}}
	cache := newMemberCache(source, time.Minute)
	clock := time.Unix(1000, 0)
	cache.now = func() time.Time { return clock }
	for range 3 {
		if _, err := cache.Get(context.Background(), "g1", "u1"); err != nil {
			t.Fatal(err)
		}
	}
	if source.calls != 1 {
		t.Fatalf("lookups within the TTL = %d, want 1", source.calls)
	}
	clock = clock.Add(2 * time.Minute)
	if _, err := cache.Get(context.Background(), "g1", "u1"); err != nil {
		t.Fatal(err)
	}
	if source.calls != 2 {
		t.Fatalf("lookups after the TTL = %d, want 2, so a revoked role is seen again", source.calls)
	}
}

func TestMemberCacheKeepsNoFailure(t *testing.T) {
	source := &fakeMembers{err: errors.New("unavailable")}
	cache := newMemberCache(source, time.Minute)
	for range 2 {
		if _, err := cache.Get(context.Background(), "g1", "u1"); err == nil {
			t.Fatal("a failed lookup came back as a member")
		}
	}
	if source.calls != 2 {
		t.Fatalf("lookups after failures = %d, want 2: a failure must not be cached", source.calls)
	}
}
