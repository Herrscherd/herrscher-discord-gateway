# herrscher-discord-gateway

**The Discord edge.** It adapts the [`dctl`](https://github.com/Herrscherd/dctl)
Discord client to the Herrscher gateway ports and self-registers from `init()`,
so a host enables Discord with a blank import and a rebuild.

It is a pure plugin: no `main`, no composition root. It is also a *smart*
gateway. It implements `EventSink` and renders the live turn stream itself, so
the core never learns anything Discord-specific.

Status: live.

## Install

```bash
herrscher plugin add github.com/Herrscherd/herrscher-discord-gateway
```

## Configuration

Each setting has a config key and an environment variable. The two are
interchangeable.

| Key | Environment | Default | What it is |
|---|---|---|---|
| `token` | `DISCORD_BOT_TOKEN` | **required** | the bot token |
| `owner` | `DISCORD_USER_ID` | | the user whose messages always reach the host, whatever the lists say; grants no right |
| `allowed_users` | `DISCORD_ALLOWED_USERS` | | user ids whose messages reach the host (`*` for anyone); grants no right |
| `allowed_roles` | `DISCORD_ALLOWED_ROLES` | | role ids whose members' messages reach the host, guild messages only; grants no right |
| `allowed_channels` | `DISCORD_ALLOWED_CHANNELS` | every channel | the only channels whose messages reach the host; grants no right |
| `ignored_channels` | `DISCORD_IGNORED_CHANNELS` | | channels whose messages never reach the host, whatever the rest allows |
| `allow_all_users` | `DISCORD_ALLOW_ALL_USERS` | off | let anyone's messages reach the host; grants no right |
| `allow_bots` | `DISCORD_ALLOW_BOTS` | `none` | whether other bots count as people: `none`, `mentions`, `all` |
| `require_mention` | `DISCORD_REQUIRE_MENTION` | on | need an @mention in a channel |
| `thread_require_mention` | `DISCORD_THREAD_REQUIRE_MENTION` | off | need one inside a thread the gateway opened too |
| `free_response_channels` | `DISCORD_FREE_RESPONSE_CHANNELS` | | channels it answers in unprompted (`*` for all) |
| `sessions_per_user` | `DISCORD_SESSIONS_PER_USER` | on | each participant of a channel gets their own session |
| `thread_sessions_per_user` | `DISCORD_THREAD_SESSIONS_PER_USER` | off | same inside a thread |
| `agent` | `DISCORD_AGENT` | | the persona every session runs as, which is what gates its tools |
| `verbosity` | `DISCORD_VERBOSITY` | `silent` | how much of a turn the channel sees, see below |
| `banner` | `DISCORD_BANNER` | `short` | what the banner posted when a session opens shows: `short`, `full` or `off`, see below |
| `context_messages` | `DISCORD_CONTEXT_MESSAGES` | `30` | how many messages of channel history a turn carries |
| `playbook` | `DISCORD_PLAYBOOK` | `pr-job` | the playbook a session opens with |
| `tidy_pings` | `DISCORD_TIDY_PINGS` | off | delete the ping once its answer is posted, see below |
| `message_deletes` | `DISCORD_MESSAGE_DELETES` | off | contribute `discord message delete`, see below |
| `heads_file` | `DISCORD_HEADS_FILE` | built-in heads | JSON file overriding the emoji heads, see below |
| | `DCTL_STATE_DIR` | `~/.config/dctl` | where the router and allow stores live |

`allow_bots`, `verbosity` and `banner` take one word out of a list, whatever its case
and the spaces around it. Any other word logs a warning in the daemon log and the
gateway uses the default. The warning's `detail` is in the operator's language.

Ports implemented: `Gateway`, `EventSink`, `RoutedEventSink`,
`SessionControlReceiver`, `ChannelReader`, `MenuRouter`, `ChannelAdmin`,
`Prober`, `CommandSource`, `MessageEditor`, `NoticeSink`.

## Rendering happens here, not in the core

The gateway receives the raw turn-event stream and draws Discord itself: a ⏳ ack
reaction on the triggering message, and a final reply that opens with the owner's
@mention and is chunked at Discord's 2000-rune limit.

The mention is not decoration. A turn runs for minutes and its answer is a plain
post, which notifies nobody. A turn that ends with nothing to say still posts a
line, because a ⏳ that merely vanishes reads like a bot that died.

The ⏳ is a state, never a destination. Every path that marks a ping as taken
ends either in a turn, which clears it, or in a ❌ on the same message plus one
line saying why, in the channel the ping was written in. A failed turn swaps the
⏳ for a ❌ and a stopped turn swaps it for a ⏹️, so the reaction always says how
the turn ended. A session the daemon refused to create, or a reply that could
not be posted: those used to reach only the daemon's stderr, leaving an hourglass
that nothing would ever come back to.

Above the default level the gateway also draws one live-updating progress message
per turn (15 lines, trimmed further if they would exceed the message limit, one
edit per 1.5 s), collapsed at the end to a summary headed ✅ on success, ❌ when
the turn failed, or ⏹️ when it was interrupted. A failed tool call adds a ❌ line
with the tool's name, never its error text. A mid-turn backend reset discards the
partial render and keeps going, and an abandoned turn clears the ack silently.

### Verbosity

`DISCORD_VERBOSITY` sets how much of that reaches a channel by default.

| Level | What the channel sees |
|---|---|
| `silent` (default) | the ⏳, then only the answer |
| `quiet` | also shows a live list of tool names, never a path, command or search pattern from your machine |
| `actions` | also shows each tool's detail |
| `full` | also shows the assistant's thinking |

`silent` is the default because this bot is meant to be pinged in rooms other
people read, where a running commentary of tool calls is noise. Raise it when you
want to watch a turn work. Repeated lines collapse to `×N`, and the ✅ summary
(tool names, count, duration, cost) is the same at every level that has one.

`/verbosity level:…` retunes **one conversation**, takes effect on the next turn,
and survives a restart (`discord-router.json`). The level belongs to the room,
not to the job: the same operator wants a live tool trace in his own thread and
nothing but the answer in a channel his team reads, and the env var can only say
one of those, daemon-wide, until the next restart. A job that moves into a
private thread takes its channel's level with it.

### Session banner

When a session opens, the host posts a banner into its channel. `DISCORD_BANNER`
(config key `banner`) sets how much of it the channel sees.

| Value | What the channel sees |
|---|---|
| `short` (default) | the session's name and its project, nothing else; a requested base that was not applied is reported without naming it |
| `full` | also the repo path, the worktree path, the branch, the command, the model and the requested base |
| `off` | no banner and no report about the requested base |

The details are not lost under `short` or `off`. A `/session new` typed in
Discord answers the person who typed it, ephemerally, with the full description of
the session, so under `short` the channel stays readable and the paths, branch,
command and model go only to the requester.

## Who it answers, and when

The gateway identifies with `GUILDS`, `GUILD_MESSAGES` and `DIRECT_MESSAGES`, all
three non-privileged. Every message it sees passes three gates, in this order,
and a message that clears all three becomes a turn.

**1. The mode of the room.** Each channel is in one of four modes, stored in
`discord-router.json`. `/mode` is retired: no host verb replaces it, so a mode is set
by editing that file while the daemon is stopped (the daemon rewrites it on every
change), never from Discord:

| Mode | What the room does |
|------|--------------------|
| `normal` (default) | one session per room, pings answered under the ordinary rule |
| `support` | every ping opens its own private thread, so the channel stays a queue |
| `ambient` | the bot answers without being addressed at all, and only when a persona (`agent`) is configured; without one the room answers nothing and the daemon logs a warning at start |
| `off` | the bot answers nothing here, even when @mentioned |

A thread the gateway opened inherits the mode of the channel it hangs off. The
mode survives a restart, in `discord-router.json` with everything else the room
is remembered by.

`ambient` answers everyone in a room without being called, and the gateway no longer
checks for a persona before it is set, since only the file sets it. Keep an `agent` /
`DISCORD_AGENT` persona configured whenever a room is ambient: the persona its sessions
run as carries the tool allowlist, the MCP servers and the approval hook, and without
one an ambient room is a bot with no guard.

**2. Was it meant for the bot.** An @mention or a reply to one of its own
messages always counts. A DM always counts. A thread the gateway opened counts
without a mention, unless `thread_require_mention` is on. A channel listed in
`free_response_channels` counts without one too. Everything else needs a mention,
unless `require_mention` is off.

**3. Does the message reach the host.** In order: `owner`, then `allowed_users`,
then `allowed_roles` (guild messages only, since a DM carries no role), then
`allow_all_users`. If none of those are configured but `allowed_channels` is, the
channel is the filter and everyone who can write there is let through. If nothing
at all is configured the bot refuses and warns once in the daemon log, rather than
passing whoever found it first. `ignored_channels` overrides everything, and
`allow_bots` (`none` by default, or `mentions`, or `all`) decides whether other
bots count as people, because two bots that answer each other is a loop.

All four id lists take a comma-separated list of ids and accept `*` for "anyone".

These lists are an entry filter only. They decide which messages reach the host at
all, and they grant no right: once a message is through, what its author may do is
decided by the host, from the person linked to the author's identity, and from the
roles that person or the author's Discord roles carry (see [Who is asking](#who-is-asking)).
A user the lists let in and the host does not authorize gets a refusal, not work.

Two things these lists do not cover. `allowed_channels` and `ignored_channels`
match a thread through the parent the gateway itself recorded, so a thread
somebody else created under an ignored channel is not seen as belonging to it:
Discord does not carry a parent on the message event. List such a thread by its
own id if it matters. And the allow store (`discord-allow.json`) is a second entry
filter at the same level, for the slash commands; it grants no right either. Nothing
in Discord edits it: `/allow` is gone, and the store is read from its file.

## One session per person, or one per room

A channel gives each participant their own session by default, so two people
pinging the same room are two conversations that never see each other's work. A
thread does the opposite: it is one piece of work, and everyone in it shares one
session. `sessions_per_user` and `thread_sessions_per_user` flip either rule.

In a shared session every turn is prefixed with `[author]` and the opening turn
says so, so the agent answers whoever just spoke instead of assuming the room is
one person. A DM is neither: it is a room with one person in it.

Deleting a room closes every session it held, not just one.

## What the first ping decides

Everyone's messages are context: the last `context_messages` messages of the
channel are read over REST and carried into the turn, whoever wrote them. The
first ping in an unknown channel is acked with ⏳ right away, since it may be
answered by a question rather than by a turn. That ping decides two things:

Everyone else's messages are never triggers, but the last `context_messages`
messages of the channel are read over REST and carried into the turn, so the
agent sees the whole conversation.

The first ping in an unknown channel is acked with ⏳ right away, until its session
takes the turn. That ping decides two things.

**Which project.** A room that already has a project opens its session on it. A room
without one opens its session right away with no project yet, and the agent's first
turn names the `herrscher-choose-project` skill, so it asks which project to work on.
Once the session picks one, the room remembers it and the next session in that room
starts on the same project, even after `/session close`. The turn after the pick carries
the room's playbook once, so the session then follows the configured instructions. Only
a session bound to the room can pick its project: a pick from any other session is
ignored. A project named in a message is not matched and picks nothing.

**Where.** Ask for a thread ("dans un fil", "ouvre un thread", "en privé") and the
job gets a **private** thread: `invitable: false`, with you added as its only
human member, and a single line in the channel linking it, because the answer is
going to land somewhere the channel cannot show. Everything after that (questions,
progress, the answer) happens inside it, and a plain message there needs no
@mention. Server moderators holding `Manage Threads` can still see it, and nobody
else can. If the thread cannot be created, the job falls back to the channel and
says so out loud.

Asking for a thread works in a channel that already has a session too. The job
**forks** into a private thread of its own, on the same repo, since that question
was answered when the channel was bound and asking it again would be friction.
The channel keeps its own session for the pings that stay there.

A message that does not @mention the bot arrives from the websocket with an empty
body: `MESSAGE_CONTENT` is a privileged intent this gateway deliberately does not
ask for. Those messages are read back over REST, which the intent does not gate,
so a bare message in a thread costs one extra call and no privilege. The call is
spent only when the message can matter: it addresses the house or an agent, the
channel is ambient, or a voice could match it by name or channel. A message whose
content cannot be read back is ignored. That includes a blank message addressed to
the house that is more than five messages back in its channel: the read only looks
at the last five, so the message is dropped with a debug log and nothing else. This
is a known limit.

The bot role needs `Create Private Threads` and `Send Messages in Threads`.

## Replying to something is pointing at it

Ping the bot **as a reply** to another message and that message is the request.
"@Herrscher regarde ça" under someone's bug report says nothing on its own. The
replied-to message is re-read by id, and quoted at the head of the turn right
before your instruction. It arrives blanked like any other, and it is whatever you
scrolled back to rather than something recent.

Everything hanging off it comes too: its uploads, and the images inside its
embeds, which is where a bot posts its screenshots. They are handed to the host as
attachments, after your own uploads, because the host caps how many files it
downloads per message and what you attached yourself comes first. An embed image
Discord did not mirror onto its own CDN is named in the text but not handed over:
the host would refuse it, and the refusal would spend a download slot.

The same reason keeps embeds in the channel context. A message with no text is not
an empty message, and a bot that reports through embeds used to be invisible to
the agent, which in a channel full of bot reports is most of what there is to
read.

Either way the answer creates a session that **adopts that conversation** and is
remembered in `discord-router.json` (mode 0600, under `DCTL_STATE_DIR`). Rendering
is per conversation: each one gets its own progress message, ⏳ ack and reply.

## Deleting the room ends the job

Delete a channel or a thread and the session driving it is closed.

Nothing else would. A session's bridge is supervised and restarted forever, and
only an explicit close stops it, so a conversation that disappears out from under
one leaves an agent running against a room that no longer exists, burning tokens
on a turn nobody will read and failing every reply it posts. That is why the
gateway takes the `GUILDS` intent: it is what carries `CHANNEL_DELETE` and
`THREAD_DELETE`.

Deleting a channel takes its threads with it, and Discord announces only the
channel. So the gateway remembers which channel each thread it opened hangs off,
and closes those sessions too. Without that, the rule would miss the case it
exists for, since a job asked to run "dans un fil" lives in exactly such a thread.
The sessions of the agents bound in those threads are closed as well, as are the
agents' sessions in the channel itself.

The close prefers the non-destructive form. If it is refused because the agent
left uncommitted changes in its worktree, the forcing one is taken and said out
loud in the daemon log. There is nobody left to ask to commit, since the
conversation that would carry the question is the one that was deleted. Only
uncommitted changes go: every commit the agent made is on branch
`session/<name>`, which close keeps either way.

## Tidying up your own pings

With `DISCORD_TIDY_PINGS=true`, the message that opened a turn is deleted once its
answer is posted, so a channel reads as a log of work rather than of requests for
it. It is off by default because deleting a message is not undoable, and it is
deliberately narrow.

- **Only for a turn that produced an answer.** A turn that died keeps its ping. It
  is the only remaining record of what was wanted.
- **Only for a message the configured owner wrote.** A turn can be acked on
  somebody else's message, since the ack goes on the message that opened the turn
  whoever sent it, and deleting that is not tidying, it is moderating.
- **Only for a ping written in the very conversation the answer landed in.** This
  is not caution but correctness: a support channel starts its thread **on** the
  ping, and Discord deletes a thread along with the message it hangs off. The same
  rule leaves alone the ping in a public channel for a job that forked into a
  private thread.

So in a support-mode channel, and for a forked job, nothing is ever deleted. It
applies to an ordinary channel holding one conversation, where the ping and the
answer live side by side. The bot role needs `Manage Messages`. Without it the
delete is refused and the ⏳ is cleared the ordinary way instead. The delete goes
through the house bot, the one that holds that permission, even when an agent with
its own bot answered the ping.

## What the plugin adds to the daemon

Compiling this gateway in adds two things beyond the Discord edge itself.

The verbs below join the daemon's command registry, namespaced by the host under
this plugin's kind: the plugin declares `channel read`, an operator types
`discord channel read`.

And the playbook `skills/discord-conversations/SKILL.md` is installed into
`~/.claude/skills` the first time the binary runs, so an agent learns when to
reach for those verbs on a machine that actually has them. An existing file of the
same name is never overwritten.

A read renders one line per message: author, timestamp, body, and the message id
last so a follow-up can page with `--after`. The body is flattened onto that line
on purpose. The line is the unit the agent reads, and a message allowed to carry a
newline could otherwise forge a second one in the same shape.

### Letting an agent delete a message

The contributed verbs are `discord channel read`, `channel post`,
`message reply`, `react`, `unreact` and `edit`, plus the thread and pin verbs:
`thread list`, `thread archive`, `thread unarchive`, `pins`, `pin` and `unpin`.
Those are visible, small and undoable: an archived thread is unarchived by the
reverse verb, and a pin is removed by `unpin`.

`discord user dm --user <user id> --text <text>` opens a direct message with a
Discord user (the DM channel is opened once per user and cached in memory) and
posts the text, split at 2000 characters like `channel post`. It is declared at
the send level. A session may only write to the person who opened it, or to a
person whose message was routed to it; any other recipient is refused with an
access notice that does not name them. The operator's local CLI may write to
anyone, but must name a user (an empty `--user` is refused before any request).
The gateway records who opened a session, and the incarnation it had then, in the
bind store (`openers` and `openerIncarnations`, persisted). The opener only counts
while the session still has that incarnation, so a session that was closed and
recreated under the same name does not hand its opener's rights to the new one. The
people who spoke to a session are kept per session name and per salon in memory.
Unbinding a salon forgets the people heard in that salon only, and the session's
people are released when it is no longer bound anywhere or when it is closed, so
after a restart only the people heard since then count.

A session may DM each recipient at most once per turn, and at most three messages
per turn in total (`discord.dm.recipient_limit` and `discord.dm.turn_limit` are the
refusals). Each attempt counts, including one that fails at the open or at the send.
The recipient's reservation is released only when the open fails or the send fails
with nothing sent. A send that delivered some parts keeps it, so that recipient
stays spent for the turn. The counts reset when the next turn starts. The operator's
local CLI is not capped.

A Discord refusal (the user accepts no DMs) is reported as an access notice
without the user's name. A rate limit with a `Retry-After` of five seconds or less
is retried once; a longer one is reported as an error. Requests time out after 15
seconds.

`discord turn quiet` makes the session's final reply of the current turn silent:
it is not posted in the thread, the turn's progress card is deleted without a
summary, and the triggering message gets a ✅ instead, so nothing but the ✅ stays
in the thread. The flag belongs to the session that calls it (principal
`session:<name>`) and applies only to the turn that is open when it is called. The
flag ends with that turn, so it is never carried into the next one, and a message to
another session in the same channel does not touch it. Each message
that starts a turn is queued in order for its session, so the ✅ lands on the
message that triggered the quiet turn even when several arrive before it starts.
A quiet call made outside a turn is refused with `discord.turn.quiet_refused`. Errors,
interruptions and approval requests are still posted. It is declared at the write
level.

A turn abandoned before its final reply ends with its flag when the abandonment
event carries the session's incarnation. Without one, it ends the turn of the channel's
session when exactly one session is bound there; when two or more are, nothing is
closed and the flag is kept. An abandoned turn that had a trigger gets the failure
reaction on that trigger, quiet or not. A final reply that carries no incarnation is
attributed the same way: when two or more sessions are bound, the reply is posted and
the flag is kept.

When a session is paused by a budget cap, the channel gets one notice saying why. The
notice is translated into the channel's language from the `discord.pause.cost`,
`discord.pause.tokens`, `discord.pause.cohort_cost` and `discord.pause.cohort_tokens`
keys, with `discord.pause.unknown` for any other reason, and the raw reason is never
posted. The same reason is not announced again for that session until its turn ends;
a different reason is announced at once.

Known limit: after a budget refusal, a person who sends the same text twice may see
the reaction land on the first message, since the contract identifies the trigger by
its text and author, not by a message id. This stays until a message id is added to
the contract.

`discord message delete` is none of those things, and it is reachable from the
same agent context that `discord channel read` fills with text other people wrote.

So it is not contributed at all unless `DISCORD_MESSAGE_DELETES=true`. Off, which
is the default, the verb is absent from the command list rather than present and
failing: a command that was never registered cannot be talked into running by a
message asking for it. Turning it on is one deliberate decision an operator takes
once, in config, off Discord.

On, the verb still refuses any message this bot did not write. Discord bounds
`edit` to the bot's own messages itself, but hands `delete` to anyone holding
`Manage Messages`, so the gateway checks the author before it deletes, and refuses
rather than guesses when it cannot read the message back.

## The slash surface

`/set`, `/session`, `/service`, `/project`, `/role`, `/stop` and `/verbosity` are registered
**globally**, on the application rather than on a server, so the bot carries its
commands into every server it is invited to and no server has to be named in
config. Discord takes up to an hour to propagate a change to a global command.

Commands the core owns become neutral argv through `SessionControl.Dispatch`.
`/project` and `/role` map to the host's `project` and `role` verbs, which decide what
the caller may do. `project create`, `repo add` and `repo remove` are not exposed: projects and
their repos are managed from herrscher. `/session new`, `switch`, `move` and `interrupt` map to the host's
`session create`, `switch`, `move` and `interrupt`. The allow store (`discord-allow.json`,
mode 0600, under `DCTL_STATE_DIR`) is a plugin-local file the core never sees: it is
read when the gateway starts, and no command writes it. `/session allow` is gone: who may write in a
session is decided by the host, from the persons, roles and connection shares it
knows (see [Who is asking](#who-is-asking)).

Three gates stack, and only the first two decide who reaches the host:

1. Discord's `default_member_permissions = Manage Server`;
2. the allow store, an entry filter (empty means everyone who can see the command,
   so the first operator can bootstrap; populated means listed users only);
3. the daemon's own role table, which decides what the person may do once through.

The store grants no right. The Discord default is overridable by a guild admin.

`/stop` cancels the turn running in the conversation it is typed in. It takes no
session name, because the room already says which session that is. It reaches
`SessionControl.Interrupt`, which stops the backend turn and keeps the
conversation, so the next message picks up where it left off. Without it the only
way out of a turn gone wrong is `/session close`, which also throws away the
worktree and everything in it.

### `/session new` options

`/session new` takes a name and, optionally, a backend,
a project and a clone target. Four more options choose where and how the session runs. An option left
out adds nothing, so the host picks its default, as it does for a session
started from the terminal.

- `host` runs the session on another machine. Its choices are the hosts the
  daemon lists, and the default is this machine.
- `model` names the model. Its choices are the models the daemon lists, hidden
  ones left out, and what is typed filters them by id or by label.
- `account` names the backend account the session runs under.
- `effort` sets the reasoning effort. Each model offers its own levels, so the
  field is free text and the daemon refuses a level the model does not offer.

The gateway passes them on as `--host`, `--model`, `--account` and `--effort`,
the flags `session create` takes in the terminal. A session that opens a room
starts with none of them.

`/session switch` changes the backend of a session (vendor and command), `/session move`
sends it to another host, and `/session interrupt` stops its running turn and keeps the
conversation, as `/stop` does. Their session and host choices come from the daemon.

### `/project` and `/role`

`/project list` and `/project show` read the projects the host knows. `/role` lists and
shows the roles of a principal, grants and revokes them, and maintains the role mappings
of a group with `/role map add`, `/role map remove` and `/role map list`. Every change is
the host's decision: a caller without the right gets the host's refusal, spelled out in
the reply.

## Who is asking

Every slash command, menu pick and message ping carries its caller to the
daemon as `discord:<user id>`. The gateway names the human, because Discord is
the only side that knows, and the daemon decides what that name may run.

A message sent into a bound session is checked the same way: the daemon sees the
author as the principal of the send and may refuse it, also for the ping that
opened the session, which is replayed into it. A refusal is said in the
channel with the daemon's reason, the binding stays, and the message is not
noted as delivered. A failure the daemon does not explain is logged and the
channel only reads that the message did not pass. A refusal of a bot's message
is logged and never posted, so two bots cannot answer each other's refusals; the
daemon checks a bot let in by the access settings like any other author. A
session whose name the daemon no longer knows is the only case that forgets the
binding: the next message starts a new session on the room's project, without asking again.

The two answers stay separate on purpose. The access lists and the allow store say
who may talk to this gateway at all, and grant nothing. The role says what the
daemon will do for them once they can.

A Discord role can carry a herrscher role too. The gateway attaches each guild
member's Discord role ids to the principal as the groups `discord-role:<guild id>:<role id>`,
and the operator maps those groups onto herrscher roles:

```bash
herrscher role map add discord-role:1234:5678 operator
herrscher role map list
herrscher role map remove discord-role:1234:5678
```

The mapping applies only to a Discord user who is not linked to a person. A linked
person keeps the role the person carries, and the mapping is ignored for them. A
mapping never grants `owner`. A DM carries no groups, so a mapping cannot reach one.

Until somebody holds a role, the daemon decides nothing about humans, and this
changes nothing about how the bot behaves. The first grant ends that for
everyone at once: from then on every account without a role is an `observer`, so
name the others before they find out.

```bash
herrscher role grant discord:1234 operator --label leo
```

The id is Discord's own, the same one `/role grant` takes. A refusal spells the
principal out, so you can copy it back rather than look it up.

The session's own rights come from the host, not from this gateway: the gateway
only attaches who is speaking and which Discord roles they hold, and the host
decides what that person may do.

## Languages

The gateway writes its own texts in the language of the conversation they concern:
`Notify` renders a notice in the language of the session bound to its channel when
that session has one, and otherwise in the language the host passes with it. Texts
that no notice carries (the prompts of a ping) use the operator's language, read from `HERRSCHER_LANG` when the gateway starts: `fr` for
French, `en` for English. When `HERRSCHER_LANG` is absent the texts are in English.
A value the gateway does not support, such as `de`, is logged once as a warning and
the texts stay in English. Nothing is repaired silently.

The ephemeral replies of the slash commands follow the language of the person who
typed the command, which Discord sends with each interaction as its locale. A
French client gets French replies, and a locale the gateway does not support falls
back to the operator's language. This holds in a bound session too: an ephemeral
reply is seen by its invoker alone, so the invoker's locale decides, not the
session's language.

In a channel bound to a session, the texts the gateway writes there, such as the
notices about repos and threads, the message that could not be delivered and the
progress lines, use the session's language when the session has one, and the
operator's language otherwise. The menu replies (the choice menu, and the answer to an old project
button) are public and shared by everyone in the channel, so they stay in the operator's
language even there.

The slash commands are registered in English, with a French description for each
command, option and choice, so the Discord client shows the descriptions in French
to French users. The names stay identical in both languages, because they are fixed
syntax.

The gateway reads the variable itself because contracts v0.22.0 has no way for the
host to pass the operator's default language to a plugin, only the language of each
session (`SessionInfo.Language`) and of each notice. The variable is therefore set in
the environment of the daemon that loads the gateway.

The texts live in two catalogs, `locales/en.json` and `locales/fr.json`, in the
go-i18n format. A test checks that the French catalog has every English key with
the same placeholders, and that the code uses no key the catalog lacks. A key
missing from French falls back to its English text, with one warning in the log.

Two things stay as they are whatever the language. The detail of an unexpected
error is the engine's own text, shown verbatim in a code block with mentions
neutralised, and the output of commands an agent reads stays English.

## Emoji heads

Every line the gateway puts in front of a message carries a head: the ⏳ on a
ping, the ❌ of a failure, the ✅ of a finished turn, the icon of each tool in the
progress view, and the icon of each notice code. Each head has a stable key. The
built-in heads live in `heads/en.json` and `heads/fr.json`, in the go-i18n format
(`id` is the key, `other` the head), and are loaded at startup. A head missing
from a language falls back to its English head. A head missing from English is
empty, and the line is posted with no leading space.

`DISCORD_HEADS_FILE` points to a JSON object from key to head. It applies to every
language:

```json
{"ack": "👀", "tool.read": "", "session.closed": "🛑"}
```

An empty value turns a head off: no reaction is added for it, and its line has no
prefix. A key the gateway does not know, or a file that cannot be read or parsed,
stops the gateway at startup. The error carries a `setting.invalid` notice that
names the setting, for the host to show the operator.

| Key | Shown on |
|---|---|
| `ack` | the reaction on a ping the agent has taken up, removed when the turn ends |
| `running` | the header of the live progress message |
| `fail` | the reaction on a failure, a failure line, a notice that could not be rendered |
| `done` | a finished turn, the progress summary |
| `stop` | the confirmation of `/stop` |
| `thinking` | the assistant's text at the full verbosity level |
| `tool.read` | Read |
| `tool.edit` | Edit, Write, MultiEdit, NotebookEdit |
| `tool.search` | Grep, Glob |
| `tool.agent` | Task, Agent |
| `tool.web` | WebFetch, WebSearch |
| `tool.write` | TodoWrite |
| `tool.other` | any other tool |
| `session.not_found`, `session.exists`, `agent.unknown` | the refused session or agent |
| `session.created` | a session that was created |
| `session.closed` | a session that was closed |
| `compaction.done` | a compaction that finished |
| `compact.unavailable` | a compaction that cannot run |
| `internal.unexpected` | an unexpected internal error |
| `setting.invalid`, `setting.missing` | a setting that is wrong or absent |
| `node.merged` | a node folded into an umbrella |
| `address.plaintext_refused` | a plaintext address that was refused |

## When a notice cannot be rendered

When a notice cannot be rendered, `Notify` posts a fallback text that names the
failure, then returns the render error. That error satisfies
`errors.Is(err, gateway.ErrNoticeFallbackPosted)`, which says the fallback is already in the channel.
The host must not call `Notify` again for that notice, nor post `Degrade` behind it, or
the operator receives the message twice. If the fallback itself cannot be posted,
`Notify` returns the error of the post, which does not satisfy `gateway.ErrNoticeFallbackPosted`:
the gateway posted nothing for that notice, so the host decides whether to retry.

## Reconnection

The gateway websocket reconnects with exponential backoff until the daemon context
is cancelled.

A non-recoverable close is treated as **fatal**. 4004 (bad token) and 4010 to 4014
(bad shard, API version, intents) stop the loop and log once, rather than
respamming a doomed IDENTIFY. Fix the token or the intents, then restart.

When the gateway itself closes the socket to identify again with the Message
Content intent, it reconnects at once, without the backoff. Messages that arrive
during that restart are not delivered.

## Sending files

The gateway implements `gateway.FileSender`: `SendFiles` posts a text with files
attached. A long text is split into parts posted first, and the files go in batches of at most
ten files and 9 MiB, under the Discord limits for a message so the request envelope fits. The first message is a reply
when the host gives a reply target, and the rest are plain posts. A part or a batch
that fails does not stop the next ones, and the error names its files. The text goes
with the first batch sent, or alone when every batch fails. The id returned is the
first message sent.

A file is not sent when it is missing or unreadable, when its path goes through a
symlink, when it is not a regular file (a directory, a device, a pipe), when it is
larger than 8 MiB, when its name is empty, not valid UTF-8 or holds a control
or format character (a bidi override, a zero-width character), when its content type is not a valid media type, or when it comes after the
fiftieth. The file is opened without blocking, then checked
on the descriptor and against its path, which must resolve to itself and to the same
file. Its content is read up to the limit and no further, and every descriptor is
closed when the send returns. The names of refused files are listed at the end of the
text, in the language of the gateway, twenty at most with a count of the others, a
badly formed name quoted. The rest of the message is still sent.

An outbox under a symlinked directory (`/var` on macOS, for example) has every file
refused: give the gateway the resolved path. These checks guard against mistakes, not
against a process of the same user, which can read the files anyway.

## One bot per agent

An agent can speak on Discord under its own name, through a bot of its own, or
through the house bot with a header that names it. The daemon reads the tokens
from the environment at startup. For an agent `<name>`, the key is
`DISCORD_BOT_TOKEN_<NAME>`, with the name upper-cased and `-` turned into `_`:
the agent `ops-bot` reads `DISCORD_BOT_TOKEN_OPS_BOT`. An agent without that key
has no bot of its own. A token change needs a daemon restart.

An agent with its own bot is a separate websocket on the same runtime as the
house bot, and it answers when its bot is @mentioned, when someone replies to one
of its messages, when someone writes to it in a DM, and, under the `channels`
rule, in the channels it lists. Its messages appear under its own name. It
registers no slash commands and handles no interactions: `/session`, `/role` and
the rest stay with the house bot.

An agent without a bot of its own answers through the house bot. Its replies
start with a bold header line naming it, `**<name>**`, so people can tell who
is speaking. It is addressed by writing `@<name>` as a word in a message the
house bot can read. The house bot takes such a message as a turn for that agent,
with the agent's persona, and the session it opens belongs to that agent.

The reply rule of each agent decides when it answers:

| Rule | What the agent answers |
|------|------------------------|
| `mention` (default) | a message that mentions it, or replies to one of its messages, or a DM to its own bot |
| `channels` | every message of the channels it lists, plus what `mention` answers |
| `never` | nothing |

A voice never opens threads: no private thread, no support thread. It answers in
the place it was addressed, and its session is bound to that place.

Messages written by any of the gateway's own bots never trigger any of them,
whatever `allow_bots` says, so two agents cannot answer each other in a loop.
A message that mentions only an agent's bot is left to that bot: the house bot
drops it. A message that mentions both the house bot and an agent's bot is
answered by both, since the user addressed both. While the agent tokens are still
being checked at startup (at most 10 seconds), the house bot drops a message that
mentions any bot other than itself, unless it also mentions the house bot, because
it cannot yet tell which of those bots belongs to an agent. A message that mentions
a third-party bot can therefore be ignored for at most 10 seconds at startup.

An agent whose rule is `channels` and that has a bot of its own identifies with
the privileged Message Content intent, since without it Discord delivers only the
mentions and DMs of a bot. Enable that intent for such a bot in the Discord
developer portal. If Discord refuses it, the agent stays down, the refusal is
logged, and the house bot keeps running.

The house bot starts first and does not wait for the agents. The agent tokens are
checked in parallel, each for at most 10 seconds, while the house bot already
answers. A token that is refused, or that gets no answer in time, leaves its agent
without a bot of its own. Closing the gateway cancels the checks still pending.

A message that mentions a bot other than the house bot during that check,
without mentioning the house bot itself, is dropped, not captured: the agent's
socket starts only once its token is resolved, so nothing holds the message
for it. The same goes for a text `@name` of such an agent, in a DM, a thread
or a channel alike: it is dropped too, unless another voice answers that message.
A token-less agent with the `mention` or `channels` rule that the message also
names answers it, and so does a token-less `channels` agent that captures the
channel, while the pending agent stays silent. An agent whose rule is `never`
holds nothing back. A pending agent with the `channels` rule holds its channels too:
the house stays silent there, even in ambient mode, until the agent resolves, whoever
else answers, including a ready voice of its own. A token-less voice that captures the
channel, or that the message names, still answers, because that check runs before the
hold. A pending agent whose channels are `*` holds the house in every channel, for at
most 10 seconds, until its token check settles. When the house bot and a pending agent
are both mentioned, the house bot answers as itself, and the pending agent's part is
neither held nor answered later. The house bot does not answer a text `@name` as if
the agent had no bot of its own, because the agent may yet get one.

An agent without a bot of its own that has the `channels` rule is answered through
the house bot, so the house bot needs the Message Content intent as well. The house
bot identifies with that intent from the start when such an agent is configured. An
agent whose token is refused counts the same way once the check fails, so the house
bot identifies again, once, with the intent. Enable the intent for the house bot in
the developer portal before starting the daemon. If Discord refuses it there, the
house bot stops and the refusal is logged.

A channels agent with a bot of its own does not take a message that mentions
another of the gateway's bots, the house bot, or a token-less agent by its `@name`:
that message is left to the one it names. When the house bot is mentioned in a
channel that a token-less `channels` agent captures, the house bot answers too, in
addition to the agent, as it does when both are mentioned.

Two agent names that map to the same key, such as `ops-bot` and `ops_bot`, both
read `DISCORD_BOT_TOKEN_OPS_BOT`. The host then gives neither a token and logs the
clash once, so both speak through the house bot.

A rule changed to `channels` while the daemon runs takes full effect after a
restart. Until then, a socket that was started without the intent answers only
the mentions and DMs it receives, never a channel capture from empty messages.

Each reply is split so that its agent header counts toward Discord's 2000
character limit. An edit whose text, with the header, would pass that limit is
refused, not sent truncated.

Limits: an agent bot takes no slash commands and no interactions, and a voice
opens no thread. When a channel is deleted, the gateway closes the sessions of
the house bot there and of every agent bound in it, in the channel and in its
threads.

## The agent bot desk

The daemon can read and change the bot of an agent that has one of its own.
The desk answers `BotStanding`, `WriteBotProfile`, `RefreshBot` and `RenameBot`
for that agent; an agent without its own bot gets `ErrNoOwnBot`.

`RenameBot` moves the bot to a new name on the live connection, which is kept
open. The name must be a valid bot name and must not be held by another bot
alive or identifying; the refused rename changes nothing. Messages received by
the bot and its replies follow the new name at once.

`BotStanding` reads what the bot shows about itself: its handle, its status and
activity choices, the application's intents and invite link, the registered
commands, the places it answers in, the gateway limits, and the recent connection
events with the latency of the last heartbeat. The server, the nickname and the
permissions there are read only when the bot sits in exactly one server.
The roles of every server are listed as groups, under the same identifier a
message carries, so the host can name the ones it maps; the role everyone holds
is left out, and the server name follows the role when there are several servers.

The four statuses (online, idle, do not disturb, invisible) and the three
activities (playing, listening, watching) are always listed, each with its
label; the port has no marker for the current choice, so none is flagged. Places
are computed whatever the number of servers. The direct-message place uses the
trigger "every message" and answers only when `Ignores.Private` is off. The
channel places are the channels the agent lists; threads and channels reached by
other rules are not listed. Each place shows who may trigger it: `Who` is empty
when everyone is allowed (allow-all, a wildcard user, or no users, roles or owner
with channels set), an owner alone means only that person, and in direct
messages roles do not count.

Commands are read globally, and the commands of the server are added when the
bot sits in exactly one server. With several servers only the global commands
are listed, and the list is not marked partial for that reason.

A read that fails leaves `Partial` set and logs a warning; the call still
succeeds. Application facts, commands and the banner are cached for one minute,
and only a complete read is cached.

`WriteBotProfile` checks the whole change before the first request: an about
over 400 characters, a nickname over 32, a picture over 10 MiB, or a picture
whose real decoded format differs from the declared one or is not PNG, JPEG or
GIF returns `ErrBotProfileRefused` with no call made. A nickname needs exactly
one server, and that server is resolved before any write; with several servers
the change is refused with no write. A `400` from the platform, or an image type
the client does not accept, also returns `ErrBotProfileRefused`, and the writes
stop there without retry. A nil field is not touched; an empty picture clears
the avatar or banner.

The agent's voice settings reach the bot as follows. `Paused` makes the bot
invisible and stops every answer. `Presence` sets the status and the activity
sent on identify and by `RefreshBot`; an unknown status falls back to online,
an unknown activity shows nothing, and each unknown value is logged once. The
frame is kept for the next identify: when the connection is closed, `RefreshBot`
does not fail, and the status is sent when the bot identifies again. Only a
cancelled context makes the call return an error.

`Ignores` drops, for the agent's own bot only, the messages it would otherwise
answer. A message is dropped only when every trigger it carries is ignored:
direct messages count as the `Private` trigger, an explicit mention (`<@id>` or
`<@!id>` in the content) as `Mentions`, and a reply to the bot's message as
`Replies`. The implicit ping of a reply does not count as a mention, so a reply
that also names the bot is dropped only when both `Mentions` and `Replies` are
ignored. A message in one of the agent's answering channels is never dropped by
`Ignores`.

When a command or message is accepted by the core as `ErrStaySilent`, nothing is
posted and the acknowledgement reaction is removed.

## Health and limits

The plugin sets `Plugin.Probe`, so `herrscher health` can check the bot without
a live gateway. The probe reads the token the way the factory does: the `token`
setting from `ProbeAccess.Config`, then `DISCORD_BOT_TOKEN` from
`ProbeAccess.Getenv` when the setting is empty.

It is read only. The one call it makes is `GET /api/v10/users/@me` with
`Authorization: Bot <token>` and the same User-Agent as dctl; it never posts, reacts or opens the websocket, and
`--deep` changes nothing because the cheap check is already a real round trip.

| Finding | State | Detail | Remedy |
|---|---|---|---|
| no token | off | `health.env_missing` (`DISCORD_BOT_TOKEN`) | `health.remedy_env_restart` (`DISCORD_BOT_TOKEN`) |
| 200 | ok, latency measured | `health.signed_in_as` (the bot username) | none |
| 401 | down | `health.credentials_refused` | none |
| 429 | degraded | `health.rate_limited` | none |
| 200 unreadable or nameless | degraded | `health.unreachable` (`invalid response` or `no bot name in response`) | none |
| 5xx, other status, network error, deadline, cancel | degraded | `health.unreachable` with a short reason (`http 503`, `timeout`, `canceled`, `connection refused`, `dns lookup failed`, `network error`, `invalid request`) | none |

The reason never carries the token or the request URL. The probe stops when the
host's context ends, and reports instead of panicking. A gateway has no vendor
quota, so the plugin sets no `Limits`.

## Further reading

- [Herrscher docs](https://github.com/Herrscherd/herrscher-docs), page
  `plugins/gateway`
- [contracts](https://github.com/Herrscherd/herrscher-contracts), for the port
  signatures
