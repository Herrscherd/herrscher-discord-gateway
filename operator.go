package discord

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/Herrscherd/dctl"
	contracts "github.com/Herrscherd/herrscher-contracts"
)

const (
	operatorOnlyMark      = "-# herrscher: for the operator only, never shown to a session\n"
	operatorPartSeparator = ","
)

var _ contracts.OperatorPoster = (*Gateway)(nil)

// PostForOperator posts text into conv for the operator alone: every part
// starts with a mark that keeps it out of the channel context and the quoted
// reply of every turn the gateway builds, and out of what Read returns. The
// id it returns names every part, for WithdrawForOperator. It satisfies
// contracts.OperatorPoster.
func (g *Gateway) PostForOperator(ctx context.Context, conv contracts.Conversation, text string) (contracts.MessageID, error) {
	limit := g.voices.textLimit(conv.ID) - utf8.RuneCountInString(operatorOnlyMark)
	var sent []string
	for _, part := range splitText(text, limit) {
		partID, err := g.postOne(ctx, conv, operatorOnlyMark+part)
		if err != nil {
			return contracts.MessageID(strings.Join(sent, operatorPartSeparator)), fmt.Errorf("discord operator post: %w", err)
		}
		sent = append(sent, string(partID))
	}
	return contracts.MessageID(strings.Join(sent, operatorPartSeparator)), nil
}

// WithdrawForOperator deletes every part of a post PostForOperator made. It
// satisfies contracts.OperatorPoster.
func (g *Gateway) WithdrawForOperator(ctx context.Context, conv contracts.Conversation, msg contracts.MessageID) error {
	var failed error
	for partID := range strings.SplitSeq(string(msg), operatorPartSeparator) {
		if partID == "" {
			continue
		}
		if err := g.c.DeleteMessage(ctx, conv.ID, partID); err != nil {
			failed = errors.Join(failed, fmt.Errorf("discord operator withdraw: %w", err))
		}
	}
	return failed
}

func operatorOnly(msg dctl.Message) bool {
	return msg.Author.Bot && strings.HasPrefix(msg.Content, operatorOnlyMark)
}
