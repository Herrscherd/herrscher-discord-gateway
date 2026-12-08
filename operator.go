package discord

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/Herrscherd/dctl"
	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
)

const (
	operatorOnlyMark      = "-# herrscher: for the operator only, never shown to a session\n"
	operatorPartSeparator = ","
)

var _ contracts.OperatorPoster = (*Gateway)(nil)

// PostNoticeForOperator posts notice, rendered in lang, into conv for the
// operator alone: every part
// carries a mark, which every other outgoing text has stripped, so a message of
// the gateway's own bots that carries it is left out of the channel context
// and the quoted reply of every turn, out of what Read returns and out of
// channel read. The id it returns names every part, for WithdrawForOperator.
// It satisfies contracts.OperatorPoster.
func (g *Gateway) PostNoticeForOperator(ctx context.Context, conv contracts.Conversation, lang i18n.Language, notice contracts.Notice) (contracts.MessageID, error) {
	text, err := g.msgs.notice(g.msgs.resolve(g.langs.pick(conv.ID, lang)), notice)
	if err != nil {
		return "", err
	}
	limit := g.voices.textLimit(conv.ID) - utf8.RuneCountInString(operatorOnlyMark)
	var sent []string
	for _, part := range splitText(withoutOperatorMark(text), limit) {
		posted, err := g.c.SendOperatorOnly(ctx, conv.ID, part)
		if err != nil {
			return contracts.MessageID(strings.Join(sent, operatorPartSeparator)), fmt.Errorf("discord operator post: %w", err)
		}
		sent = append(sent, string(msgID(posted)))
	}
	return contracts.MessageID(strings.Join(sent, operatorPartSeparator)), nil
}

// WithdrawForOperator deletes every part of a post PostNoticeForOperator made. It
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

func operatorPost(msg dctl.Message, owns func(userID string) bool) bool {
	return owns(msg.Author.ID) && strings.Contains(msg.Content, operatorOnlyMark)
}

func withoutOperatorMark(text string) string {
	for strings.Contains(text, operatorOnlyMark) {
		text = strings.ReplaceAll(text, operatorOnlyMark, "")
	}
	return text
}

func (g *Gateway) ownsAuthor(userID string) bool {
	return userID != "" && (userID == g.selfID || g.voices.owns(userID))
}

func (p *Platform) ownsAuthor(userID string) bool {
	return userID != "" && (userID == p.selfID || p.bots.owns(userID))
}

func (s speaker) frameOperator(content string) (string, error) {
	text := s.header + operatorOnlyMark + withoutOperatorMark(content)
	if n := utf8.RuneCountInString(text); n > gatewayMaxLen {
		return "", fmt.Errorf("%w: %d characters, the limit is %d", errTooLong, n, gatewayMaxLen)
	}
	return text, nil
}
