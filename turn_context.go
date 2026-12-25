package discord

import (
	"context"
	"strings"

	"github.com/Herrscherd/dctl"
	contracts "github.com/Herrscherd/herrscher-contracts"
)

const (
	capabilityDM          = "discord user dm writes privately to a member, see the skill discord-conversations"
	capabilityQuiet       = "discord turn quiet ends the turn without a reply in the channel"
	capabilityReactions   = "discord message react adds a reaction to a message"
	platformName          = "Discord"
	platformKind          = "discord"
	chooseProjectPlaybook = "herrscher-choose-project"
)

type placeNames struct {
	server string
	room   string
}

type placeNamer interface {
	PlaceNames(ctx context.Context, channelID string) (placeNames, error)
}

func (g *Gateway) offeredCapabilities() []string {
	var out []string
	if g.dms != nil {
		out = append(out, capabilityDM)
	}
	if g.sinks != nil {
		out = append(out, capabilityQuiet)
	}
	if g.Manifest().Capabilities.Reactions {
		out = append(out, capabilityReactions)
	}
	return out
}

type openingTurn struct {
	playbook string
}

func (r *router) turnContext(ctx context.Context, msg messageCreate, ref *dctl.Message, opening *openingTurn, shared bool) *contracts.TurnContext {
	turn := &contracts.TurnContext{
		Place:        r.turnPlace(ctx, msg),
		Speaker:      contracts.TurnSpeaker{Name: msg.Author.Username, ID: msg.Author.ID},
		Shared:       shared,
		Opening:      opening != nil,
		Capabilities: r.cfg.capabilities,
		Recent:       r.recentMessages(ctx, msg),
	}
	if ref != nil {
		if text := quotedText(*ref); text != "" {
			turn.Quoted = &contracts.TurnMessage{Author: ref.Author.Username, Text: text}
		}
	}
	if opening != nil {
		turn.Playbook = opening.playbook
	}
	return turn
}

func (r *router) turnPlace(ctx context.Context, msg messageCreate) contracts.TurnPlace {
	place := contracts.TurnPlace{
		Platform:     platformName,
		PlatformKind: platformKind,
		RoomKind:     roomKindOf(r.chatKind(msg.ChannelID, msg.direct())),
	}
	namer, ok := r.c.(placeNamer)
	if !ok {
		return place
	}
	names, err := namer.PlaceNames(ctx, msg.ChannelID)
	if err != nil {
		r.log.Warn("place names read failed", "err", err)
	}
	place.Server, place.Room = names.server, names.room
	return place
}

func roomKindOf(kind chatKind) string {
	switch kind {
	case chatDM:
		return contracts.RoomDirect
	case chatThread:
		return contracts.RoomThread
	case chatChannel:
	}
	return contracts.RoomChannel
}

func (r *router) recentMessages(ctx context.Context, msg messageCreate) []contracts.TurnMessage {
	if r.cfg.contextMessages <= 0 {
		return nil
	}
	msgs, err := r.c.ReadMessages(ctx, msg.ChannelID, r.cfg.contextMessages, "")
	if err != nil {
		r.log.Warn("context read failed", "err", err)
		return nil
	}
	var out []contracts.TurnMessage
	for i := range msgs {
		prev := msgs[i]
		if prev.ID == msg.ID || operatorPost(prev, r.acl.owns) {
			continue
		}
		if text := historyText(prev); text != "" {
			out = append(out, contracts.TurnMessage{Author: prev.Author.Username, Text: text})
		}
	}
	return out
}

func historyText(msg dctl.Message) string {
	var lines []string
	if body := flattenLines(strings.TrimSpace(msg.Content)); body != "" {
		lines = append(lines, body)
	}
	return strings.Join(append(lines, describe(msg)...), "\n")
}
