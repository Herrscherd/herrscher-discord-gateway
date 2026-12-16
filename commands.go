package discord

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/Herrscherd/dctl"
	contracts "github.com/Herrscherd/herrscher-contracts"
)

var _ contracts.CommandSource = (*Gateway)(nil)

const readCap = 100

// Commands are the verbs this gateway contributes to the daemon's registry. They
// are declared unprefixed, the host namespaces them under this plugin's kind,
// so what an operator types is `discord channel read`. Spelling "discord" here
// would produce `discord discord channel read`.
//
// Help and parameter texts are catalog keys, so a host resolves them in its own
// language. It satisfies contracts.CommandSource.
func (g *Gateway) Commands() []contracts.Cmd {
	cmds := []contracts.Cmd{
		declared(contracts.New("channel", "read").
			Access(contracts.ResourceConnection, contracts.LevelRead).
			Help("discord.help.channel_read").
			Param("id", "discord.param.channel_id", true).
			ValueParam("limit", "discord.param.limit", false).
			ValueParam("after", "discord.param.after", false).
			Do(g.readChannel)),
		declared(contracts.New("channel", "post").
			Access(contracts.ResourceConnection, contracts.LevelSend).
			Help("discord.help.channel_post").
			Param("id", "discord.param.channel_id", true).
			Param("text", "discord.param.text", true).
			Do(g.postChannel)),
		declared(contracts.New("user", "dm").
			Access(contracts.ResourceConnection, contracts.LevelSend).
			Help("discord.help.user_dm").
			Param("user", "discord.param.user_id", true).
			Param("text", "discord.param.text", true).
			Do(g.dmUser)),
		declared(contracts.New("turn", "quiet").
			Access(contracts.ResourceConnection, contracts.LevelWrite).
			Help("discord.help.turn_quiet").
			Do(g.silenceTurn)),
		declared(contracts.New("message", "reply").
			Access(contracts.ResourceConnection, contracts.LevelSend).
			Help("discord.help.message_reply").
			Param("id", "discord.param.channel_id", true).
			Param("to", "discord.param.reply_to", true).
			Param("text", "discord.param.text", true).
			Do(g.replyMessage)),
		declared(contracts.New("message", "react").
			Access(contracts.ResourceConnection, contracts.LevelWrite).
			Help("discord.help.message_react").
			Param("id", "discord.param.channel_id", true).
			Param("msg", "discord.param.message_id", true).
			Param("emoji", "discord.param.emoji_add", true).
			Do(g.reactMessage)),
		declared(contracts.New("message", "unreact").
			Access(contracts.ResourceConnection, contracts.LevelWrite).
			Help("discord.help.message_unreact").
			Param("id", "discord.param.channel_id", true).
			Param("msg", "discord.param.message_id", true).
			Param("emoji", "discord.param.emoji_remove", true).
			Do(g.unreactMessage)),
		declared(contracts.New("message", "edit").
			Access(contracts.ResourceConnection, contracts.LevelWrite).
			Help("discord.help.message_edit").
			Param("id", "discord.param.channel_id", true).
			Param("msg", "discord.param.message_id", true).
			Param("text", "discord.param.new_body", true).
			Do(g.editMessage)),
		declared(contracts.New("thread", "list").
			Access(contracts.ResourceConnection, contracts.LevelRead).
			Help("discord.help.thread_list").
			Param("id", "discord.param.channel_id", true).
			Do(g.listThreads)),
		declared(contracts.New("thread", "archive").
			Access(contracts.ResourceConnection, contracts.LevelWrite).
			Help("discord.help.thread_archive").
			Param("id", "discord.param.thread_id", true).
			Do(g.archiveThread)),
		declared(contracts.New("thread", "unarchive").
			Access(contracts.ResourceConnection, contracts.LevelWrite).
			Help("discord.help.thread_unarchive").
			Param("id", "discord.param.thread_id", true).
			Do(g.unarchiveThread)),
		declared(contracts.New("pins").
			Access(contracts.ResourceConnection, contracts.LevelRead).
			Help("discord.help.pins").
			Param("id", "discord.param.channel_id", true).
			Do(g.listPins)),
		declared(contracts.New("pin").
			Access(contracts.ResourceConnection, contracts.LevelWrite).
			Help("discord.help.pin").
			Param("id", "discord.param.channel_id", true).
			Param("msg", "discord.param.message_id", true).
			Do(g.pinMessage)),
		declared(contracts.New("unpin").
			Access(contracts.ResourceConnection, contracts.LevelWrite).
			Help("discord.help.unpin").
			Param("id", "discord.param.channel_id", true).
			Param("msg", "discord.param.message_id", true).
			Do(g.unpinMessage)),
	}
	if g.deletes {
		cmds = append(cmds, declared(contracts.New("message", "delete").
			Access(contracts.ResourceConnection, contracts.LevelWrite).
			Help("discord.help.message_delete").
			Param("id", "discord.param.channel_id", true).
			Param("msg", "discord.param.message_id", true).
			Do(g.deleteMessage)))
	}
	return cmds
}

func (g *Gateway) readChannel(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	limit, _ := input.Lookup("limit")
	after, _ := input.Lookup("after")
	msgs, err := g.c.ReadMessages(ctx, input.Args["id"], capLimit(limit, readCap), after)
	if err != nil {
		return contracts.Result{}, fmt.Errorf("discord channel read: %w", err)
	}
	kept := slices.DeleteFunc(msgs, func(msg dctl.Message) bool { return operatorPost(msg, g.ownsAuthor) })
	return contracts.DataResult(renderMessages(g.msgs, kept)), nil
}

func (g *Gateway) postChannel(ctx context.Context, in contracts.Input) (contracts.Result, error) {
	sent, err := g.Post(ctx, contracts.Conversation{ID: in.Args["id"]}, in.Args["text"])
	if err != nil {
		return contracts.Result{}, err
	}
	return contracts.DataResult(g.msgs.say("discord.result.posted", map[string]any{idArg: string(sent)})), nil
}

func (g *Gateway) replyMessage(ctx context.Context, in contracts.Input) (contracts.Result, error) {
	sent, err := g.Reply(ctx, contracts.Conversation{ID: in.Args["id"]}, contracts.MessageID(in.Args["to"]), in.Args["text"])
	if err != nil {
		return contracts.Result{}, err
	}
	return contracts.DataResult(g.msgs.say("discord.result.replied", map[string]any{idArg: string(sent)})), nil
}

func (g *Gateway) reactMessage(ctx context.Context, in contracts.Input) (contracts.Result, error) {
	if err := g.c.React(ctx, in.Args["id"], in.Args["msg"], in.Args["emoji"]); err != nil {
		return contracts.Result{}, fmt.Errorf("discord message react: %w", err)
	}
	return contracts.DataResult(g.msgs.say("discord.result.reacted", nil)), nil
}

func (g *Gateway) unreactMessage(ctx context.Context, in contracts.Input) (contracts.Result, error) {
	if err := g.c.Unreact(ctx, in.Args["id"], in.Args["msg"], in.Args["emoji"]); err != nil {
		return contracts.Result{}, fmt.Errorf("discord message unreact: %w", err)
	}
	return contracts.DataResult(g.msgs.say("discord.result.unreacted", nil)), nil
}

func (g *Gateway) editMessage(ctx context.Context, in contracts.Input) (contracts.Result, error) {
	if err := g.Edit(ctx, in.Args["id"], in.Args["msg"], in.Args["text"]); err != nil {
		return contracts.Result{}, err
	}
	return contracts.DataResult(g.msgs.say("discord.result.edited", nil)), nil
}

func (g *Gateway) deleteMessage(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	if err := g.ownMessage(ctx, input.Args["id"], input.Args["msg"]); err != nil {
		return contracts.Result{}, err
	}
	if err := g.Delete(ctx, input.Args["id"], input.Args["msg"]); err != nil {
		return contracts.Result{}, err
	}
	return contracts.DataResult(g.msgs.say("discord.result.deleted", nil)), nil
}

func (g *Gateway) listThreads(ctx context.Context, in contracts.Input) (contracts.Result, error) {
	threads, err := g.c.ActiveThreads(ctx, in.Args["id"])
	if err != nil {
		return contracts.Result{}, fmt.Errorf("discord thread list: %w", err)
	}
	return contracts.DataResult(renderThreads(g.msgs, threads)), nil
}

func renderThreads(texts messages, threads []dctl.Channel) string {
	if len(threads) == 0 {
		return texts.say("discord.command.no_threads", nil)
	}
	lines := make([]string, 0, len(threads))
	for _, thread := range threads {
		lines = append(lines, thread.ID+" "+neutralise(thread.Name))
	}
	return strings.Join(lines, "\n")
}

func (g *Gateway) archiveThread(ctx context.Context, in contracts.Input) (contracts.Result, error) {
	if err := g.c.ArchiveThread(ctx, in.Args["id"]); err != nil {
		return contracts.Result{}, fmt.Errorf("discord thread archive: %w", err)
	}
	return contracts.DataResult(g.msgs.say("discord.result.archived", nil)), nil
}

func (g *Gateway) unarchiveThread(ctx context.Context, in contracts.Input) (contracts.Result, error) {
	if err := g.c.UnarchiveThread(ctx, in.Args["id"]); err != nil {
		return contracts.Result{}, fmt.Errorf("discord thread unarchive: %w", err)
	}
	return contracts.DataResult(g.msgs.say("discord.result.unarchived", nil)), nil
}

func (g *Gateway) listPins(ctx context.Context, in contracts.Input) (contracts.Result, error) {
	pins, err := g.c.PinnedMessages(ctx, in.Args["id"])
	if err != nil {
		return contracts.Result{}, fmt.Errorf("discord pins: %w", err)
	}
	kept := slices.DeleteFunc(pins, func(msg dctl.Message) bool { return operatorPost(msg, g.ownsAuthor) })
	return contracts.DataResult(renderMessages(g.msgs, kept)), nil
}

func (g *Gateway) pinMessage(ctx context.Context, in contracts.Input) (contracts.Result, error) {
	if err := g.c.PinMessage(ctx, in.Args["id"], in.Args["msg"]); err != nil {
		return contracts.Result{}, fmt.Errorf("discord pin: %w", err)
	}
	return contracts.DataResult(g.msgs.say("discord.result.pinned", nil)), nil
}

func (g *Gateway) unpinMessage(ctx context.Context, in contracts.Input) (contracts.Result, error) {
	if err := g.c.UnpinMessage(ctx, in.Args["id"], in.Args["msg"]); err != nil {
		return contracts.Result{}, fmt.Errorf("discord unpin: %w", err)
	}
	return contracts.DataResult(g.msgs.say("discord.result.unpinned", nil)), nil
}

var (
	errOwnIDUnknown  = errors.New("this bot's own id is unknown, so authorship cannot be checked")
	errMessageGone   = errors.New("no such message")
	errNotOwnMessage = errors.New("only this bot's own messages can be deleted")
)

func (g *Gateway) ownMessage(ctx context.Context, channelID, messageID string) error {
	if g.selfID == "" {
		return fmt.Errorf("discord message delete: %w", errOwnIDUnknown)
	}
	fetched, err := g.c.GetMessage(ctx, channelID, messageID)
	if err != nil {
		return fmt.Errorf("discord message delete: read message %s: %w", messageID, err)
	}
	if fetched == nil {
		return fmt.Errorf("discord message delete: message %s is not in channel %s: %w", messageID, channelID, errMessageGone)
	}
	if fetched.Author.ID != g.selfID {
		return fmt.Errorf("discord message delete: message %s was written by %s, not by this bot: %w", messageID, authorOf(*fetched), errNotOwnMessage)
	}
	return nil
}

func capLimit(v string, ceiling int) int {
	number, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil || number < 1 || number > ceiling {
		return ceiling
	}
	return number
}

func renderMessages(texts messages, msgs []dctl.Message) string {
	if len(msgs) == 0 {
		return texts.say("discord.command.no_messages", nil)
	}
	var builder strings.Builder
	for i := range msgs {
		msg := msgs[i]
		fmt.Fprintf(&builder, "%s %s: %s  [%s]\n",
			authorOf(msg), msg.Timestamp, bodyOf(texts, msg), msg.ID)
	}
	return builder.String()
}

func bodyOf(texts messages, msg dctl.Message) string {
	body := flattenLines(strings.TrimSpace(msg.Content))
	if body != "" {
		return body
	}
	if n := len(msg.Attachments); n > 0 {
		return texts.say("discord.command.attachments", map[string]any{countArg: n, nameArg: neutralise(msg.Attachments[0].Filename)})
	}
	if len(msg.Embeds) > 0 {
		return texts.say("discord.command.embed", nil)
	}
	return ""
}

func flattenLines(text string) string {
	r := strings.NewReplacer("\r\n", `\n`, "\n", `\n`, "\r", `\n`)
	return r.Replace(text)
}

func authorOf(msg dctl.Message) string {
	if msg.Author.Username != "" {
		return msg.Author.Username
	}
	return msg.Author.ID
}
