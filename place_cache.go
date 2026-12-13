package discord

import (
	"context"
	"sync"
	"time"
)

const placeTTL = 5 * time.Minute

type placeRoom struct {
	name    string
	guildID string
}

type placeCache struct {
	mu      sync.Mutex
	ttl     time.Duration
	now     func() time.Time
	rooms   map[string]placeRoomEntry
	servers map[string]placeServerEntry
}

type placeRoomEntry struct {
	room  placeRoom
	until time.Time
}

type placeServerEntry struct {
	name  string
	until time.Time
}

func newPlaceCache() *placeCache {
	return &placeCache{
		ttl:     placeTTL,
		now:     time.Now,
		rooms:   make(map[string]placeRoomEntry),
		servers: make(map[string]placeServerEntry),
	}
}

func (p *placeCache) names(ctx context.Context, bot discordClient, channelID string) (placeNames, error) {
	room, err := p.room(ctx, bot, channelID)
	if err != nil {
		return placeNames{}, err
	}
	if room.guildID == "" {
		return placeNames{room: room.name}, nil
	}
	server, err := p.server(ctx, bot, room.guildID)
	return placeNames{server: server, room: room.name}, err
}

func (p *placeCache) room(ctx context.Context, bot discordClient, channelID string) (placeRoom, error) {
	p.mu.Lock()
	entry, ok := p.rooms[channelID]
	p.mu.Unlock()
	if ok && p.now().Before(entry.until) {
		return entry.room, nil
	}
	channel, err := bot.c.Channels().Get(ctx, channelID)
	if err != nil {
		return placeRoom{}, err
	}
	room := placeRoom{name: channel.Name, guildID: channel.GuildID}
	p.mu.Lock()
	p.rooms[channelID] = placeRoomEntry{room: room, until: p.now().Add(p.ttl)}
	p.mu.Unlock()
	return room, nil
}

func (p *placeCache) server(ctx context.Context, bot discordClient, guildID string) (string, error) {
	p.mu.Lock()
	entry, ok := p.servers[guildID]
	p.mu.Unlock()
	if ok && p.now().Before(entry.until) {
		return entry.name, nil
	}
	guilds, err := bot.c.Guilds().List(ctx)
	if err != nil {
		return "", err
	}
	until := p.now().Add(p.ttl)
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, guild := range guilds {
		p.servers[guild.ID] = placeServerEntry{name: guild.Name, until: until}
	}
	return guildNameOf(guilds, guildID), nil
}
