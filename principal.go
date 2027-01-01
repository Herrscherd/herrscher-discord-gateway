package discord

import (
	"context"

	"github.com/Herrscherd/dctl"
	contracts "github.com/Herrscherd/herrscher-contracts"
)

const (
	principalPrefix = "discord:"
	roleGroupPrefix = "discord-role:"
)

type memberLookup interface {
	Get(ctx context.Context, guildID, userID string) (*dctl.GuildMember, error)
}

func principalOf(ix dctl.Interaction) string {
	return principalOfUser(ix.UserID())
}

func principalOfAuthor(msg messageCreate) string {
	return principalOfUser(msg.Author.ID)
}

func principalOfUser(userID string) string {
	if userID == "" {
		return ""
	}
	return principalPrefix + userID
}

func roleGroups(guildID string, roles []string) []string {
	if guildID == "" || len(roles) == 0 {
		return nil
	}
	groups := make([]string, 0, len(roles))
	for _, role := range roles {
		groups = append(groups, roleGroup(guildID, role))
	}
	return groups
}

func roleGroup(guildID, role string) string {
	return roleGroupPrefix + guildID + ":" + role
}

func messagePrincipal(ctx context.Context, msg messageCreate) context.Context {
	ctx = contracts.WithPrincipal(ctx, principalOfAuthor(msg))
	var roles []string
	if msg.Member != nil {
		roles = msg.Member.Roles
	}
	return contracts.WithPrincipalGroups(ctx, roleGroups(msg.GuildID, roles))
}

func (s *slash) interactionPrincipal(ctx context.Context, interaction dctl.Interaction) context.Context {
	ctx = contracts.WithPrincipal(ctx, principalOf(interaction))
	if interaction.GuildID == "" || s.members == nil {
		return ctx
	}
	member, err := s.members.Get(ctx, interaction.GuildID, interaction.UserID())
	if err != nil {
		s.log.Warn("member roles unavailable, the interaction carries no role groups", "err", err)
		return ctx
	}
	return contracts.WithPrincipalGroups(ctx, roleGroups(interaction.GuildID, member.Roles))
}
