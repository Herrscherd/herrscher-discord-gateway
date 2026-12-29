package discord

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Herrscherd/dctl"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/plugin"
)

var _ plugin.CommandSource = (*Gateway)(nil)

const (
	readCap          = 100
	discordWaitLimit = 5 * time.Minute
)

// Commands are the verbs this gateway contributes to the daemon's registry. They
// are declared unprefixed, the host namespaces them under this plugin's kind,
// so what an operator types is `discord channel read`. Spelling "discord" here
// would produce `discord discord channel read`.
//
// Help and parameter texts are catalog keys, so a host resolves them in its own
// language. It satisfies plugin.CommandSource.
func (g *Gateway) Commands() ([]command.Command, error) {
	var errs []error
	name := func(text string) command.Name {
		parsed, err := command.ParseName(text)
		if err != nil {
			errs = append(errs, err)
		}
		return parsed
	}
	messageLeaves := []command.LeafNode{
		command.Leaf(name("reply"), contracts.EffectSend, g.replyMessage).
			Access(contracts.ResourceConnection).
			Bound(discordWaitLimit).
			Help("discord.help.message_reply").
			Param("id", "discord.param.channel_id", true).
			Param("to", "discord.param.reply_to", true).
			Param("text", "discord.param.text", true),
		command.Leaf(name("react"), contracts.EffectWrite, g.reactMessage).
			Access(contracts.ResourceConnection).
			Bound(discordWaitLimit).
			Help("discord.help.message_react").
			Param("id", "discord.param.channel_id", true).
			Param("msg", "discord.param.message_id", true).
			Param("emoji", "discord.param.emoji_add", true),
		command.Leaf(name("unreact"), contracts.EffectWrite, g.unreactMessage).
			Access(contracts.ResourceConnection).
			Bound(discordWaitLimit).
			Help("discord.help.message_unreact").
			Param("id", "discord.param.channel_id", true).
			Param("msg", "discord.param.message_id", true).
			Param("emoji", "discord.param.emoji_remove", true),
		command.Leaf(name("edit"), contracts.EffectWrite, g.editMessage).
			Access(contracts.ResourceConnection).
			Bound(discordWaitLimit).
			Help("discord.help.message_edit").
			Param("id", "discord.param.channel_id", true).
			Param("msg", "discord.param.message_id", true).
			Param("text", "discord.param.new_body", true),
	}
	if g.deletes {
		messageLeaves = append(messageLeaves, command.Leaf(name("delete"), contracts.EffectWrite, g.deleteMessage).
			Access(contracts.ResourceConnection).
			Bound(discordWaitLimit).
			Help("discord.help.message_delete").
			Param("id", "discord.param.channel_id", true).
			Param("msg", "discord.param.message_id", true))
	}
	commands := []command.Command{
		command.Group(name("channel"),
			command.Leaf(name("read"), contracts.EffectRead, g.readChannel).
				Access(contracts.ResourceConnection).
				Bound(discordWaitLimit).
				Help("discord.help.channel_read").
				Param("id", "discord.param.channel_id", true).
				ValueParam("limit", "discord.param.limit", false).
				ValueParam("after", "discord.param.after", false),
			command.Leaf(name("post"), contracts.EffectSend, g.postChannel).
				Access(contracts.ResourceConnection).
				Bound(discordWaitLimit).
				Help("discord.help.channel_post").
				Param("id", "discord.param.channel_id", true).
				Param("text", "discord.param.text", true),
		),
		command.Group(name("user"),
			command.Leaf(name("dm"), contracts.EffectSend, g.dmUser).
				Access(contracts.ResourceConnection).
				Bound(discordWaitLimit).
				Help("discord.help.user_dm").
				Param("user", "discord.param.user_id", true).
				Param("text", "discord.param.text", true),
		),
		command.Group(name("turn"),
			command.Leaf(name("quiet"), contracts.EffectWrite, g.silenceTurn).
				Access(contracts.ResourceConnection).
				Help("discord.help.turn_quiet"),
		),
		command.Group(name("message"), messageLeaves...),
		command.Group(name("thread"),
			command.Leaf(name("list"), contracts.EffectRead, g.listThreads).
				Access(contracts.ResourceConnection).
				Bound(discordWaitLimit).
				Help("discord.help.thread_list").
				Param("id", "discord.param.channel_id", true),
			command.Leaf(name("archive"), contracts.EffectWrite, g.archiveThread).
				Access(contracts.ResourceConnection).
				Bound(discordWaitLimit).
				Help("discord.help.thread_archive").
				Param("id", "discord.param.thread_id", true),
			command.Leaf(name("unarchive"), contracts.EffectWrite, g.unarchiveThread).
				Access(contracts.ResourceConnection).
				Bound(discordWaitLimit).
				Help("discord.help.thread_unarchive").
				Param("id", "discord.param.thread_id", true),
		),
		command.Leaf(name("pins"), contracts.EffectRead, g.listPins).
			Access(contracts.ResourceConnection).
			Bound(discordWaitLimit).
			Help("discord.help.pins").
			Param("id", "discord.param.channel_id", true),
		command.Leaf(name("pin"), contracts.EffectWrite, g.pinMessage).
			Access(contracts.ResourceConnection).
			Bound(discordWaitLimit).
			Help("discord.help.pin").
			Param("id", "discord.param.channel_id", true).
			Param("msg", "discord.param.message_id", true),
		command.Leaf(name("unpin"), contracts.EffectWrite, g.unpinMessage).
			Access(contracts.ResourceConnection).
			Bound(discordWaitLimit).
			Help("discord.help.unpin").
			Param("id", "discord.param.channel_id", true).
			Param("msg", "discord.param.message_id", true),
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	return commands, nil
}

func (g *Gateway) readChannel(ctx context.Context, input command.Input) (contracts.Result, error) {
	limit, _ := input.Lookup("limit")
	after, _ := input.Lookup("after")
	msgs, err := g.c.ReadMessages(ctx, input.Args["id"], capLimit(limit, readCap), after)
	if err != nil {
		return contracts.Result{}, fmt.Errorf("discord channel read: %w", err)
	}
	kept := slices.DeleteFunc(msgs, func(msg dctl.Message) bool { return operatorPost(msg, g.ownsAuthor) })
	return contracts.DataResult(renderMessages(g.msgs, kept)), nil
}

func (g *Gateway) postChannel(ctx context.Context, in command.Input) (contracts.Result, error) {
	sent, err := g.Post(ctx, contracts.Conversation{ID: in.Args["id"]}, in.Args["text"])
	if err != nil {
		return contracts.Result{}, err
	}
	return contracts.DataResult(g.msgs.say("discord.result.posted", map[string]any{idArg: string(sent)})), nil
}

func (g *Gateway) replyMessage(ctx context.Context, in command.Input) (contracts.Result, error) {
	sent, err := g.Reply(ctx, contracts.Conversation{ID: in.Args["id"]}, contracts.MessageID(in.Args["to"]), in.Args["text"])
	if err != nil {
		return contracts.Result{}, err
	}
	return contracts.DataResult(g.msgs.say("discord.result.replied", map[string]any{idArg: string(sent)})), nil
}

func (g *Gateway) reactMessage(ctx context.Context, in command.Input) (contracts.Result, error) {
	if err := g.c.React(ctx, in.Args["id"], in.Args["msg"], in.Args["emoji"]); err != nil {
		return contracts.Result{}, fmt.Errorf("discord message react: %w", err)
	}
	return contracts.DataResult(g.msgs.say("discord.result.reacted", nil)), nil
}

func (g *Gateway) unreactMessage(ctx context.Context, in command.Input) (contracts.Result, error) {
	if err := g.c.Unreact(ctx, in.Args["id"], in.Args["msg"], in.Args["emoji"]); err != nil {
		return contracts.Result{}, fmt.Errorf("discord message unreact: %w", err)
	}
	return contracts.DataResult(g.msgs.say("discord.result.unreacted", nil)), nil
}

func (g *Gateway) editMessage(ctx context.Context, in command.Input) (contracts.Result, error) {
	if err := g.Edit(ctx, in.Args["id"], in.Args["msg"], in.Args["text"]); err != nil {
		return contracts.Result{}, err
	}
	return contracts.DataResult(g.msgs.say("discord.result.edited", nil)), nil
}

func (g *Gateway) deleteMessage(ctx context.Context, input command.Input) (contracts.Result, error) {
	if err := g.ownMessage(ctx, input.Args["id"], input.Args["msg"]); err != nil {
		return contracts.Result{}, err
	}
	if err := g.Delete(ctx, input.Args["id"], input.Args["msg"]); err != nil {
		return contracts.Result{}, err
	}
	return contracts.DataResult(g.msgs.say("discord.result.deleted", nil)), nil
}

func (g *Gateway) listThreads(ctx context.Context, in command.Input) (contracts.Result, error) {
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

func (g *Gateway) archiveThread(ctx context.Context, in command.Input) (contracts.Result, error) {
	if err := g.c.ArchiveThread(ctx, in.Args["id"]); err != nil {
		return contracts.Result{}, fmt.Errorf("discord thread archive: %w", err)
	}
	return contracts.DataResult(g.msgs.say("discord.result.archived", nil)), nil
}

func (g *Gateway) unarchiveThread(ctx context.Context, in command.Input) (contracts.Result, error) {
	if err := g.c.UnarchiveThread(ctx, in.Args["id"]); err != nil {
		return contracts.Result{}, fmt.Errorf("discord thread unarchive: %w", err)
	}
	return contracts.DataResult(g.msgs.say("discord.result.unarchived", nil)), nil
}

func (g *Gateway) listPins(ctx context.Context, in command.Input) (contracts.Result, error) {
	pins, err := g.c.PinnedMessages(ctx, in.Args["id"])
	if err != nil {
		return contracts.Result{}, fmt.Errorf("discord pins: %w", err)
	}
	kept := slices.DeleteFunc(pins, func(msg dctl.Message) bool { return operatorPost(msg, g.ownsAuthor) })
	return contracts.DataResult(renderMessages(g.msgs, kept)), nil
}

func (g *Gateway) pinMessage(ctx context.Context, in command.Input) (contracts.Result, error) {
	if err := g.c.PinMessage(ctx, in.Args["id"], in.Args["msg"]); err != nil {
		return contracts.Result{}, fmt.Errorf("discord pin: %w", err)
	}
	return contracts.DataResult(g.msgs.say("discord.result.pinned", nil)), nil
}

func (g *Gateway) unpinMessage(ctx context.Context, in command.Input) (contracts.Result, error) {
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
