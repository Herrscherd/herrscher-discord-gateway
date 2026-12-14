package discord

import (
	"context"
	"strings"

	"github.com/Herrscherd/dctl"
	contracts "github.com/Herrscherd/herrscher-contracts"
)

func (r *router) bindKnownRepo(ctx context.Context, ctrl contracts.SessionControl, task job, msg messageCreate) bool {
	value := r.binds.Repo(task.parent)
	if value == "" {
		return false
	}
	r.bindOrFail(ctx, ctrl, task, value, msg)
	return true
}

func (r *router) bindOrFail(ctx context.Context, ctrl contracts.SessionControl, task job, value string, m messageCreate) {
	if failure := r.bind(ctx, ctrl, task, value, m, true); failure != "" {
		r.sinks.at(task.conv).fail(ctx, failure)
	}
}

func (r *router) askProject(ctx context.Context, task job, msg messageCreate, projects []contracts.ProjectInfo) {
	conv := task.conv
	r.mu.Lock()
	r.pending[conv] = msg
	r.jobs[conv] = task
	r.mu.Unlock()

	prompt := r.msgs.say("discord.project.ask", nil)
	if len(projects) > selectMenuMax {
		prompt = r.msgs.say("discord.project.ask_capped", map[string]any{"Question": prompt, countArg: len(projects), "Shown": selectMenuMax})
	}
	replyTo := msg.ID
	if conv != msg.ChannelID {
		replyTo = ""
	}
	if _, err := r.c.SendSelectMenu(ctx, conv, replyTo, prompt, BindCustomID(conv), projectOptions(projects)); err != nil {
		r.log.Warn("project menu failed", "err", err)
		r.mu.Lock()
		delete(r.pending, conv)
		delete(r.jobs, conv)
		r.mu.Unlock()
		r.sinks.at(conv).fail(ctx, r.msgs.say("discord.project.menu_failed", nil))
	}
}

func projectOptions(projects []contracts.ProjectInfo) []dctl.SelectOption {
	opts := make([]dctl.SelectOption, 0, min(len(projects), selectMenuMax))
	for _, project := range projects {
		if len(opts) == selectMenuMax {
			break
		}
		opts = append(opts, dctl.SelectOption{
			Label:       project.Name,
			Value:       projectValue(project.Name),
			Description: truncateRunes(strings.Join(project.Repos, ", "), choiceCharsMax),
		})
	}
	return opts
}

func repoOf(ctrl contracts.SessionControl, session string) (string, bool) {
	items := ctrl.Sessions()
	for i := range items {
		item := items[i]
		if item.Name != session {
			continue
		}
		if item.Project == "" {
			return "", false
		}
		return projectValue(item.Project), true
	}
	return "", false
}

func projectValue(name string) string {
	return "local:" + name
}
