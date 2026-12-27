package discord

import (
	"log/slog"
	"slices"
	"sync"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

const (
	presenceOnline    = "online"
	presenceIdle      = "idle"
	presenceDND       = "dnd"
	presenceInvisible = "invisible"
	defaultPresence   = presenceOnline
	activityPlaying   = "playing"
	activityListening = "listening"
	activityWatching  = "watching"
	activityGame      = 0
	activityListen    = 2
	activityWatch     = 3
	opPresenceUpdate  = 3
)

func presenceStatuses() []string {
	return []string{presenceOnline, presenceIdle, presenceDND, presenceInvisible}
}

type presenceFrame struct {
	Since      *int               `json:"since"`
	Activities []presenceActivity `json:"activities"`
	Status     string             `json:"status"`
	AFK        bool               `json:"afk"`
}

type presenceActivity struct {
	Name string `json:"name"`
	Type int    `json:"type"`
}

type presenceUpdate struct {
	Op int           `json:"op"`
	D  presenceFrame `json:"d"`
}

type presenceWarnings struct {
	mu   sync.Mutex
	seen map[string]bool
}

func (w *presenceWarnings) first(key string) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.seen == nil {
		w.seen = make(map[string]bool)
	}
	if w.seen[key] {
		return false
	}
	w.seen[key] = true
	return true
}

func idlePresence() presenceFrame {
	return presenceFrame{Status: defaultPresence, Activities: []presenceActivity{}}
}

func presenceFor(voice contracts.AgentVoice, seen *presenceWarnings, log *slog.Logger) presenceFrame {
	frame := idlePresence()
	if voice.Paused {
		frame.Status = presenceInvisible
		return frame
	}
	frame.Status = statusOf(voice.Presence.Status, seen, log)
	if activity, ok := activityOf(voice.Presence, seen, log); ok {
		frame.Activities = append(frame.Activities, activity)
	}
	return frame
}

func statusOf(status string, seen *presenceWarnings, log *slog.Logger) string {
	if status == "" {
		return defaultPresence
	}
	if slices.Contains(presenceStatuses(), status) {
		return status
	}
	if seen.first("status:" + status) {
		log.Warn("unknown bot status, the default one is kept", "status", status)
	}
	return defaultPresence
}

func activityOf(presence contracts.BotPresence, seen *presenceWarnings, log *slog.Logger) (presenceActivity, bool) {
	if presence.Activity == "" || presence.Text == "" {
		return presenceActivity{}, false
	}
	kind, known := activityKind(presence.Activity)
	if !known {
		if seen.first("activity:" + presence.Activity) {
			log.Warn("unknown bot activity, no activity is shown", "activity", presence.Activity)
		}
		return presenceActivity{}, false
	}
	return presenceActivity{Name: presence.Text, Type: kind}, true
}

func activityKind(name string) (int, bool) {
	switch name {
	case activityPlaying:
		return activityGame, true
	case activityListening:
		return activityListen, true
	case activityWatching:
		return activityWatch, true
	}
	return 0, false
}
