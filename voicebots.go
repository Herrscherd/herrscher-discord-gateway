package discord

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"unicode/utf8"

	"github.com/Herrscherd/dctl"

	"github.com/Herrscherd/herrscher-contracts/gateway"
)

var (
	errBotNameTaken = errors.New("another live bot already has this name")
	errBadBotName   = errors.New("the new name is not a valid bot name")
)

type ownBot struct {
	client *dctl.Client
	global *dctl.Client
	appID  string
}

type agentSlot struct {
	name      string
	resolving bool
}

type voiceBots struct {
	house  *dctl.Client
	places *placeCache

	mu         sync.Mutex
	own        map[string]ownBot
	slots      map[string]*agentSlot
	sockets    map[string]*ws
	generation uint64
}

func newVoiceBots(house *dctl.Client) *voiceBots {
	return &voiceBots{house: house, places: newPlaceCache(), own: make(map[string]ownBot), slots: make(map[string]*agentSlot), sockets: make(map[string]*ws)}
}

func (b *voiceBots) slot(agent string) *agentSlot {
	if known, ok := b.slots[agent]; ok {
		return known
	}
	added := &agentSlot{name: agent}
	b.slots[agent] = added
	return added
}

func (b *voiceBots) nameOf(slot *agentSlot) string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return slot.name
}

func (b *voiceBots) attach(slot *agentSlot, socket *ws) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.sockets[slot.name] = socket
}

func (b *voiceBots) socketOf(agent string) *ws {
	if b == nil {
		return nil
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.sockets[agent]
}

func (b *voiceBots) register(slot *agentSlot, client *dctl.Client, appID string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.own[slot.name] = ownBot{client: client, appID: appID}
	b.generation++
}

func (b *voiceBots) registerGlobal(slot *agentSlot, global *dctl.Client) {
	b.mu.Lock()
	defer b.mu.Unlock()
	own := b.own[slot.name]
	own.global = global
	b.own[slot.name] = own
}

func (b *voiceBots) version() uint64 {
	if b == nil {
		return 0
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.generation
}

func (b *voiceBots) expect(agents []string) []*agentSlot {
	if b == nil {
		return nil
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	slots := make([]*agentSlot, 0, len(agents))
	for _, agent := range agents {
		slot := b.slot(agent)
		slot.resolving = true
		slots = append(slots, slot)
	}
	b.generation++
	return slots
}

func (b *voiceBots) settle(slot *agentSlot) {
	if b == nil {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	slot.resolving = false
	if _, live := b.own[slot.name]; !live && b.slots[slot.name] == slot {
		delete(b.slots, slot.name)
	}
	b.generation++
}

func (b *voiceBots) resolvingAgent(agent string) bool {
	if b == nil {
		return false
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	slot, ok := b.slots[agent]
	return ok && slot.resolving
}

func (b *voiceBots) awaiting() bool {
	if b == nil {
		return false
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, slot := range b.slots {
		if slot.resolving {
			return true
		}
	}
	return false
}

func (b *voiceBots) rename(agent, next string) error {
	if b == nil {
		return gateway.ErrNoOwnBot
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	slot, ok := b.slots[agent]
	if !ok {
		return gateway.ErrNoOwnBot
	}
	if agent == next {
		return nil
	}
	if !validAgent(next) {
		return fmt.Errorf("%w: %q", errBadBotName, next)
	}
	if _, taken := b.slots[next]; taken {
		return fmt.Errorf("%w: %q", errBotNameTaken, next)
	}
	delete(b.slots, agent)
	b.slots[next] = slot
	slot.name = next
	if bot, live := b.own[agent]; live {
		delete(b.own, agent)
		b.own[next] = bot
	}
	if socket, connected := b.sockets[agent]; connected {
		delete(b.sockets, agent)
		b.sockets[next] = socket
	}
	b.generation++
	return nil
}

func (b *voiceBots) ownOf(agent string) (ownBot, bool) {
	if b == nil || agent == "" {
		return ownBot{}, false
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	bot, ok := b.own[agent]
	return bot, ok
}

func (b *voiceBots) owns(userID string) bool {
	if b == nil || userID == "" {
		return false
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, bot := range b.own {
		if bot.appID == userID {
			return true
		}
	}
	return false
}

func (b *voiceBots) agentAppIDs() []string {
	if b == nil {
		return nil
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	ids := make([]string, 0, len(b.own))
	for _, bot := range b.own {
		ids = append(ids, bot.appID)
	}
	return ids
}

func (b *voiceBots) headerOf(conv string) string {
	agent := addressOf(conv).agent
	if _, ok := b.ownOf(agent); ok {
		return ""
	}
	return agentHeader(agent)
}

func (b *voiceBots) textLimit(conv string) int {
	return gatewayMaxLen - utf8.RuneCountInString(b.headerOf(conv))
}

func (b *voiceBots) menuLimit(conv string) int {
	return gatewayMaxLen - utf8.RuneCountInString(agentHeader(addressOf(conv).agent))
}

type speaker struct {
	client  *dctl.Client
	channel string
	header  string
}

func (s speaker) limit() int {
	return gatewayMaxLen - utf8.RuneCountInString(s.header)
}

func (s speaker) frame(content string) (string, error) {
	text := s.header + withoutOperatorMark(content)
	if n := utf8.RuneCountInString(text); n > gatewayMaxLen {
		return "", fmt.Errorf("%w: %d characters, the limit is %d", errTooLong, n, gatewayMaxLen)
	}
	return text, nil
}

func (s speaker) post(ctx context.Context, content string) error {
	text, err := s.frame(content)
	if err != nil {
		return err
	}
	_, err = s.client.Messages().Send(ctx, s.channel, text)
	return err
}

func (b *voiceBots) at(conv string) speaker {
	addr := addressOf(conv)
	if bot, ok := b.ownOf(addr.agent); ok {
		return speaker{client: bot.client, channel: addr.channel}
	}
	return speaker{client: b.house, channel: addr.channel, header: agentHeader(addr.agent)}
}

func (b *voiceBots) houseAt(conv string) speaker {
	return speaker{client: b.house, channel: addressOf(conv).channel}
}

func (b *voiceBots) menuAt(conv string) speaker {
	addr := addressOf(conv)
	return speaker{client: b.house, channel: addr.channel, header: agentHeader(addr.agent)}
}

func splitText(text string, limit int) []string {
	parts := chunkText(text, limit)
	if len(parts) == 0 {
		return []string{text}
	}
	return parts
}
