package discord

import "github.com/Herrscherd/dctl"

const principalPrefix = "discord:"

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
