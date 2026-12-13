package discord

import (
	"context"
	"sync"
	"time"

	"github.com/Herrscherd/dctl"
)

const memberRolesTTL = 30 * time.Second

type cachedMember struct {
	member  *dctl.GuildMember
	expires time.Time
}

type memberCache struct {
	source  memberLookup
	ttl     time.Duration
	now     func() time.Time
	mu      sync.Mutex
	entries map[string]cachedMember
}

func newMemberCache(source memberLookup, ttl time.Duration) *memberCache {
	return &memberCache{source: source, ttl: ttl, now: time.Now, entries: make(map[string]cachedMember)}
}

func (c *memberCache) Get(ctx context.Context, guildID, userID string) (*dctl.GuildMember, error) {
	key := guildID + ":" + userID
	now := c.now()
	c.mu.Lock()
	entry, found := c.entries[key]
	c.mu.Unlock()
	if found && now.Before(entry.expires) {
		return entry.member, nil
	}
	member, err := c.source.Get(ctx, guildID, userID)
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for stale, held := range c.entries {
		if !now.Before(held.expires) {
			delete(c.entries, stale)
		}
	}
	c.entries[key] = cachedMember{member: member, expires: now.Add(c.ttl)}
	return member, nil
}
