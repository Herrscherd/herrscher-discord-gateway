package discord

import (
	"github.com/Herrscherd/dctl"
	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
)

type labelSet struct {
	texts map[i18n.Language]map[string]string
}

func newLabels(msgs messages) labelSet {
	return labelSet{texts: map[i18n.Language]map[string]string{
		i18n.English: slashTextsIn(msgs, i18n.English),
		i18n.French:  slashTextsIn(msgs, i18n.French),
	}}
}

func slashTextsIn(msgs messages, lang i18n.Language) map[string]string {
	return map[string]string{
		"discord.slash.set":                     msgs.sayIn(lang, "discord.slash.set", nil),
		"discord.slash.set.home":                msgs.sayIn(lang, "discord.slash.set.home", nil),
		"discord.slash.set.home.channel":        msgs.sayIn(lang, "discord.slash.set.home.channel", nil),
		"discord.slash.set.source":              msgs.sayIn(lang, "discord.slash.set.source", nil),
		"discord.slash.set.source.path":         msgs.sayIn(lang, "discord.slash.set.source.path", nil),
		"discord.slash.session":                 msgs.sayIn(lang, "discord.slash.session", nil),
		"discord.slash.session.new":             msgs.sayIn(lang, "discord.slash.session.new", nil),
		"discord.slash.session.create.name":     msgs.sayIn(lang, "discord.slash.session.create.name", nil),
		"discord.slash.session.create.cmd":      msgs.sayIn(lang, "discord.slash.session.create.cmd", nil),
		"discord.slash.session.create.shared":   msgs.sayIn(lang, "discord.slash.session.create.shared", nil),
		"discord.slash.session.create.backend":  msgs.sayIn(lang, "discord.slash.session.create.backend", nil),
		"discord.slash.session.create.project":  msgs.sayIn(lang, "discord.slash.session.create.project", nil),
		"discord.slash.session.create.clone":    msgs.sayIn(lang, "discord.slash.session.create.clone", nil),
		"discord.slash.session.create.host":     msgs.sayIn(lang, "discord.slash.session.create.host", nil),
		"discord.slash.session.create.model":    msgs.sayIn(lang, "discord.slash.session.create.model", nil),
		"discord.slash.session.create.account":  msgs.sayIn(lang, "discord.slash.session.create.account", nil),
		"discord.slash.session.create.effort":   msgs.sayIn(lang, "discord.slash.session.create.effort", nil),
		"discord.slash.session.close":           msgs.sayIn(lang, "discord.slash.session.close", nil),
		"discord.slash.session.close.name":      msgs.sayIn(lang, "discord.slash.session.close.name", nil),
		"discord.slash.session.close.force":     msgs.sayIn(lang, "discord.slash.session.close.force", nil),
		"discord.slash.session.list":            msgs.sayIn(lang, "discord.slash.session.list", nil),
		"discord.slash.session.who":             msgs.sayIn(lang, "discord.slash.session.who", nil),
		"discord.slash.session.who.name":        msgs.sayIn(lang, "discord.slash.session.who.name", nil),
		"discord.slash.session.switch":          msgs.sayIn(lang, "discord.slash.session.switch", nil),
		"discord.slash.session.switch.name":     msgs.sayIn(lang, "discord.slash.session.switch.name", nil),
		"discord.slash.session.switch.vendor":   msgs.sayIn(lang, "discord.slash.session.switch.vendor", nil),
		"discord.slash.session.switch.cmd":      msgs.sayIn(lang, "discord.slash.session.switch.cmd", nil),
		"discord.slash.session.switch.model":    msgs.sayIn(lang, "discord.slash.session.switch.model", nil),
		"discord.slash.session.switch.handoff":  msgs.sayIn(lang, "discord.slash.session.switch.handoff", nil),
		"discord.slash.session.move":            msgs.sayIn(lang, "discord.slash.session.move", nil),
		"discord.slash.session.move.name":       msgs.sayIn(lang, "discord.slash.session.move.name", nil),
		"discord.slash.session.move.host":       msgs.sayIn(lang, "discord.slash.session.move.host", nil),
		"discord.slash.session.move.wait":       msgs.sayIn(lang, "discord.slash.session.move.wait", nil),
		"discord.slash.session.interrupt":       msgs.sayIn(lang, "discord.slash.session.interrupt", nil),
		"discord.slash.session.interrupt.name":  msgs.sayIn(lang, "discord.slash.session.interrupt.name", nil),
		"discord.slash.project":                 msgs.sayIn(lang, "discord.slash.project", nil),
		"discord.slash.project.list":            msgs.sayIn(lang, "discord.slash.project.list", nil),
		"discord.slash.project.show":            msgs.sayIn(lang, "discord.slash.project.show", nil),
		"discord.slash.project.show.name":       msgs.sayIn(lang, "discord.slash.project.show.name", nil),
		"discord.slash.role":                    msgs.sayIn(lang, "discord.slash.role", nil),
		"discord.slash.role.list":               msgs.sayIn(lang, "discord.slash.role.list", nil),
		"discord.slash.role.show":               msgs.sayIn(lang, "discord.slash.role.show", nil),
		"discord.slash.role.show.principal":     msgs.sayIn(lang, "discord.slash.role.show.principal", nil),
		"discord.slash.role.grant":              msgs.sayIn(lang, "discord.slash.role.grant", nil),
		"discord.slash.role.grant.principal":    msgs.sayIn(lang, "discord.slash.role.grant.principal", nil),
		"discord.slash.role.grant.role":         msgs.sayIn(lang, "discord.slash.role.grant.role", nil),
		"discord.slash.role.grant.label":        msgs.sayIn(lang, "discord.slash.role.grant.label", nil),
		"discord.slash.role.revoke":             msgs.sayIn(lang, "discord.slash.role.revoke", nil),
		"discord.slash.role.revoke.principal":   msgs.sayIn(lang, "discord.slash.role.revoke.principal", nil),
		"discord.slash.role.map":                msgs.sayIn(lang, "discord.slash.role.map", nil),
		"discord.slash.role.map.add":            msgs.sayIn(lang, "discord.slash.role.map.add", nil),
		"discord.slash.role.map.add.group":      msgs.sayIn(lang, "discord.slash.role.map.add.group", nil),
		"discord.slash.role.map.add.role":       msgs.sayIn(lang, "discord.slash.role.map.add.role", nil),
		"discord.slash.role.map.remove":         msgs.sayIn(lang, "discord.slash.role.map.remove", nil),
		"discord.slash.role.map.remove.group":   msgs.sayIn(lang, "discord.slash.role.map.remove.group", nil),
		"discord.slash.role.map.list":           msgs.sayIn(lang, "discord.slash.role.map.list", nil),
		"discord.slash.service":                 msgs.sayIn(lang, "discord.slash.service", nil),
		"discord.slash.service.restart":         msgs.sayIn(lang, "discord.slash.service.restart", nil),
		"discord.slash.service.update":          msgs.sayIn(lang, "discord.slash.service.update", nil),
		"discord.slash.service.update.no_pull":  msgs.sayIn(lang, "discord.slash.service.update.no_pull", nil),
		"discord.slash.stop":                    msgs.sayIn(lang, "discord.slash.stop", nil),
		"discord.slash.verbosity":               msgs.sayIn(lang, "discord.slash.verbosity", nil),
		"discord.slash.verbosity.level":         msgs.sayIn(lang, "discord.slash.verbosity.level", nil),
		"discord.slash.verbosity.level.silent":  msgs.sayIn(lang, "discord.slash.verbosity.level.silent", nil),
		"discord.slash.verbosity.level.quiet":   msgs.sayIn(lang, "discord.slash.verbosity.level.quiet", nil),
		"discord.slash.verbosity.level.actions": msgs.sayIn(lang, "discord.slash.verbosity.level.actions", nil),
		"discord.slash.verbosity.level.full":    msgs.sayIn(lang, "discord.slash.verbosity.level.full", nil),
	}
}

func discordLocale(lang i18n.Language) (dctl.Locale, bool) {
	switch lang {
	case i18n.English:
		return "", false
	case i18n.French:
		return dctl.LocaleFR, true
	}
	return "", false
}

func (lab labelSet) english(key string) string {
	return lab.texts[i18n.English][key]
}

func (lab labelSet) translations(key string, apply func(dctl.Locale, string)) {
	for _, lang := range i18n.Languages() {
		locale, ok := discordLocale(lang)
		if !ok {
			continue
		}
		apply(locale, lab.texts[lang][key])
	}
}

func (lab labelSet) command(name, key string) *dctl.Command {
	cmd := dctl.NewCommand(name, lab.english(key))
	lab.translations(key, func(locale dctl.Locale, text string) {
		cmd.Loc(locale, name, text)
	})
	return cmd
}

func (lab labelSet) option(opt dctl.Option, name, key string) dctl.Option {
	lab.translations(key, func(locale dctl.Locale, text string) {
		opt = opt.Loc(locale, name, text)
	})
	return opt
}

func (lab labelSet) choice(value any, key string) dctl.Choice {
	choice := dctl.NewChoice(lab.english(key), value)
	lab.translations(key, func(locale dctl.Locale, text string) {
		choice = choice.Loc(locale, text)
	})
	return choice
}

func (lab labelSet) sub(name, key string, opts ...dctl.Option) dctl.Option {
	return lab.option(dctl.Sub(name, lab.english(key), opts...), name, key)
}

func (lab labelSet) group(name, key string, subs ...dctl.Option) dctl.Option {
	return lab.option(dctl.Group(name, lab.english(key), subs...), name, key)
}

func (lab labelSet) str(name, key string, required bool) dctl.Option {
	return lab.option(dctl.String(name, lab.english(key), required), name, key)
}

func (lab labelSet) boolean(name, key string) dctl.Option {
	return lab.option(dctl.Bool(name, lab.english(key), false), name, key)
}

func (lab labelSet) channel(name, key string, required bool) dctl.Option {
	return lab.option(dctl.ChannelOpt(name, lab.english(key), required), name, key)
}

func commandSet(lab labelSet) *dctl.Command {
	return lab.command("set", "discord.slash.set").
		Perms(dctl.PermManageGuild).
		With(
			lab.sub("home", "discord.slash.set.home",
				lab.channel("channel", "discord.slash.set.home.channel", true)),
			lab.sub("source", "discord.slash.set.source",
				lab.str("path", "discord.slash.set.source.path", true)),
		)
}

func sessionCreateOptions(lab labelSet) []dctl.Option {
	return []dctl.Option{
		lab.str("name", "discord.slash.session.create.name", true),
		lab.str("cmd", "discord.slash.session.create.cmd", false),
		lab.boolean("shared", "discord.slash.session.create.shared"),
		lab.str("backend", "discord.slash.session.create.backend", false).
			Choices(dctl.NewChoice("stream", "stream"), dctl.NewChoice("oneshot", "oneshot")),
		lab.str("project", "discord.slash.session.create.project", false).Autocomplete(),
		lab.str("clone", "discord.slash.session.create.clone", false),
		lab.str("host", "discord.slash.session.create.host", false).Autocomplete(),
		lab.str("model", "discord.slash.session.create.model", false).Autocomplete(),
		lab.str("account", "discord.slash.session.create.account", false),
		lab.str("effort", "discord.slash.session.create.effort", false),
	}
}

func commandSession(lab labelSet) *dctl.Command {
	return lab.command(sessionVerb, "discord.slash.session").
		Perms(dctl.PermManageGuild).
		With(
			lab.sub("new", "discord.slash.session.new", sessionCreateOptions(lab)...),
			lab.sub(
				"close", "discord.slash.session.close",
				lab.str("name", "discord.slash.session.close.name", true).Autocomplete(),
				lab.boolean("force", "discord.slash.session.close.force"),
			),
			lab.sub("list", "discord.slash.session.list"),
			lab.sub("who", "discord.slash.session.who",
				lab.str("name", "discord.slash.session.who.name", true).Autocomplete()),
			lab.sub(
				"switch", "discord.slash.session.switch",
				lab.str("name", "discord.slash.session.switch.name", true).Autocomplete(),
				lab.str("vendor", "discord.slash.session.switch.vendor", true),
				lab.str("cmd", "discord.slash.session.switch.cmd", true),
				lab.str("model", "discord.slash.session.switch.model", false).Autocomplete(),
				lab.str("handoff", "discord.slash.session.switch.handoff", false).
					Choices(handoffChoices()...),
			),
			lab.sub(
				"move", "discord.slash.session.move",
				lab.str("name", "discord.slash.session.move.name", true).Autocomplete(),
				lab.str("host", "discord.slash.session.move.host", true).Autocomplete(),
				lab.boolean("wait", "discord.slash.session.move.wait"),
			),
			lab.sub("interrupt", "discord.slash.session.interrupt",
				lab.str("name", "discord.slash.session.interrupt.name", true).Autocomplete()),
		)
}

func commandProject(lab labelSet) *dctl.Command {
	return lab.command("project", "discord.slash.project").
		Perms(dctl.PermManageGuild).
		With(
			lab.sub("list", "discord.slash.project.list"),
			lab.sub("show", "discord.slash.project.show",
				lab.str("name", "discord.slash.project.show.name", true).Autocomplete()),
		)
}

func commandRole(lab labelSet) *dctl.Command {
	return lab.command("role", "discord.slash.role").
		Perms(dctl.PermManageGuild).
		With(
			lab.sub("list", "discord.slash.role.list"),
			lab.sub("show", "discord.slash.role.show",
				lab.str("principal", "discord.slash.role.show.principal", false)),
			lab.sub(
				"grant", "discord.slash.role.grant",
				lab.str("principal", "discord.slash.role.grant.principal", true),
				lab.str("role", "discord.slash.role.grant.role", true),
				lab.str("label", "discord.slash.role.grant.label", false),
			),
			lab.sub("revoke", "discord.slash.role.revoke",
				lab.str("principal", "discord.slash.role.revoke.principal", true)),
			lab.group(
				"map", "discord.slash.role.map",
				lab.sub(
					"add", "discord.slash.role.map.add",
					lab.str("group", "discord.slash.role.map.add.group", true),
					lab.str("role", "discord.slash.role.map.add.role", true),
				),
				lab.sub("remove", "discord.slash.role.map.remove",
					lab.str("group", "discord.slash.role.map.remove.group", true)),
				lab.sub("list", "discord.slash.role.map.list"),
			),
		)
}

func commandService(lab labelSet) *dctl.Command {
	return lab.command("service", "discord.slash.service").
		Perms(dctl.PermManageGuild).
		With(
			lab.sub("restart", "discord.slash.service.restart"),
			lab.sub("update", "discord.slash.service.update",
				lab.boolean("no_pull", "discord.slash.service.update.no_pull")),
		)
}

func commandStop(lab labelSet) *dctl.Command {
	return lab.command("stop", "discord.slash.stop").
		Perms(dctl.PermManageGuild)
}

func commandVerbosity(lab labelSet) *dctl.Command {
	return lab.command("verbosity", "discord.slash.verbosity").
		Perms(dctl.PermManageGuild).
		With(lab.str("level", "discord.slash.verbosity.level", true).Choices(verbosityChoices(lab)...))
}

func handoffChoices() []dctl.Choice {
	modes := contracts.HandoffModes()
	choices := make([]dctl.Choice, 0, len(modes))
	for _, mode := range modes {
		choices = append(choices, dctl.NewChoice(string(mode), string(mode)))
	}
	return choices
}

func verbosityChoices(lab labelSet) []dctl.Choice {
	levels := verbosities()
	choices := make([]dctl.Choice, 0, len(levels))
	for _, level := range levels {
		choices = append(choices, lab.choice(level.String(), "discord.slash.verbosity.level."+level.String()))
	}
	return choices
}
