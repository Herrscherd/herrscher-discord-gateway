package discord

import (
	"context"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func (r *router) bindOrFail(ctx context.Context, ctrl contracts.SessionControl, task job, project string, m messageCreate) {
	if failure := r.bind(ctx, ctrl, task, project, m); failure != "" {
		r.sinks.at(task.conv).fail(ctx, failure)
	}
}

func knownProject(value string) string {
	project, _ := strings.CutPrefix(value, "local:")
	return project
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
		return item.Project, true
	}
	return "", false
}

func projectValue(name string) string {
	return "local:" + name
}
