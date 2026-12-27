package discord

import (
	"sync"
	"time"

	"github.com/Herrscherd/dctl"
	contracts "github.com/Herrscherd/herrscher-contracts"
)

const factsTTL = time.Minute

type slowFacts struct {
	application dctl.Application
	commands    []dctl.RegisteredCommand
	banner      contracts.Picture
}

type cachedFacts struct {
	facts slowFacts
	at    time.Time
}

type factCache struct {
	mu      sync.Mutex
	now     func() time.Time
	entries map[string]cachedFacts
}

func (c *factCache) clock() time.Time {
	if c.now == nil {
		return time.Now()
	}
	return c.now()
}

func (c *factCache) get(agent string) (slowFacts, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.entries[agent]
	if !ok || c.clock().Sub(entry.at) > factsTTL {
		return slowFacts{}, false
	}
	return entry.facts, true
}

func (c *factCache) put(agent string, facts slowFacts) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries == nil {
		c.entries = make(map[string]cachedFacts)
	}
	c.entries[agent] = cachedFacts{facts: facts, at: c.clock()}
}

func (c *factCache) forget(agent string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.entries, agent)
}
