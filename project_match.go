package discord

import (
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

const minProjectToken = 4

func projectNamedIn(text string, projects []contracts.ProjectInfo) (contracts.ProjectInfo, bool) {
	tokens := tokenSet(outsideAngles(text))
	var named contracts.ProjectInfo
	found := false
	for _, project := range projects {
		if !namesProject(tokens, project) {
			continue
		}
		if found {
			return contracts.ProjectInfo{}, false
		}
		named, found = project, true
	}
	return named, found
}

func namesProject(tokens map[string]bool, project contracts.ProjectInfo) bool {
	for _, label := range projectLabels(project) {
		if len([]rune(label)) >= minProjectToken && tokens[label] {
			return true
		}
	}
	return false
}

func projectLabels(project contracts.ProjectInfo) []string {
	labels := []string{strings.ToLower(project.Name), lastSegment(project.Name), strings.ToLower(project.Abbrev)}
	for _, repo := range project.Repos {
		labels = append(labels, strings.ToLower(repo), lastSegment(repo))
	}
	return labels
}

func lastSegment(name string) string {
	if i := strings.LastIndexByte(name, '/'); i >= 0 {
		name = name[i+1:]
	}
	return strings.ToLower(name)
}
