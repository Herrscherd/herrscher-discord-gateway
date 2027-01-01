package discord

import (
	"context"
	"fmt"
	"strings"

	"github.com/Herrscherd/dctl"

	"github.com/Herrscherd/herrscher-contracts/gateway"
)

const (
	placeMentionOpen  = "<#"
	placeMentionClose = ">"
	placeNamePrefix   = "#"
)

type placeRef struct {
	id   string
	name string
}

func parsePlaceRef(text string) placeRef {
	text = strings.TrimSpace(text)
	if id, ok := mentionInner(text); ok {
		return placeRef{id: id}
	}
	if name, ok := strings.CutPrefix(text, placeNamePrefix); ok {
		return placeRef{name: name}
	}
	if isSnowflake(text) {
		return placeRef{id: text}
	}
	return placeRef{name: text}
}

func mentionInner(text string) (string, bool) {
	inner, ok := strings.CutPrefix(text, placeMentionOpen)
	if !ok {
		return "", false
	}
	return strings.CutSuffix(inner, placeMentionClose)
}

func (r placeRef) matches(channel dctl.Channel) bool {
	if r.id != "" {
		return channel.ID == r.id
	}
	return r.name != "" && strings.EqualFold(channel.Name, r.name)
}

func isPlaceType(kind int) bool {
	return kind == dctl.ChannelText || kind == dctl.ChannelNews
}

// FindBotPlace returns the identifier of the one conversation that text names, among the text and announcement channels the bot of agent can read and write in.
func (g *Gateway) FindBotPlace(ctx context.Context, agent, text string) (string, error) {
	bot, ok := g.ownBotOf(agent)
	if !ok {
		return "", gateway.ErrNoOwnBot
	}
	ctx, cancel := context.WithTimeout(ctx, g.deskTimeout())
	defer cancel()
	found, err := writablePlaces(ctx, bot.client, parsePlaceRef(text))
	if err != nil {
		return "", fmt.Errorf("find bot place: %w", err)
	}
	switch len(found) {
	case 0:
		return "", gateway.ErrUnknownBotPlace
	case 1:
		return found[0].ID, nil
	}
	return "", gateway.ErrAmbiguousBotPlace
}

func writablePlaces(ctx context.Context, client *dctl.Client, ref placeRef) ([]dctl.Channel, error) {
	guilds, err := client.Guilds().List(ctx)
	if err != nil {
		return nil, err
	}
	var found []dctl.Channel
	for index := range guilds {
		places, readErr := writablePlacesIn(ctx, client, guilds[index].ID, ref)
		if readErr != nil {
			return nil, readErr
		}
		found = append(found, places...)
	}
	return found, nil
}

func writablePlacesIn(ctx context.Context, client *dctl.Client, guildID string, ref placeRef) ([]dctl.Channel, error) {
	channels, err := client.Channels().List(ctx, guildID)
	if err != nil {
		return nil, err
	}
	named := namedPlaces(channels, ref)
	if len(named) == 0 {
		return nil, nil
	}
	perm, err := client.Self().Permissions(ctx, guildID)
	if err != nil {
		return nil, err
	}
	if !grants(perm, permView) || !grants(perm, permSend) {
		return nil, nil
	}
	return named, nil
}

func namedPlaces(channels []dctl.Channel, ref placeRef) []dctl.Channel {
	var named []dctl.Channel
	for index := range channels {
		if isPlaceType(channels[index].Type) && ref.matches(channels[index]) {
			named = append(named, channels[index])
		}
	}
	return named
}
