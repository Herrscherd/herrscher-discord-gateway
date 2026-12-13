package discord

import (
	"sync"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

type incarnationNames struct {
	mu    sync.Mutex
	names map[string]string
}

func (n *incarnationNames) nameOf(incarnation string, sessions func() []contracts.SessionInfo) string {
	if name, known := n.lookup(incarnation); known {
		return name
	}
	n.replace(sessions())
	name, _ := n.lookup(incarnation)
	return name
}

func (n *incarnationNames) lookup(incarnation string) (string, bool) {
	n.mu.Lock()
	defer n.mu.Unlock()
	name, known := n.names[incarnation]
	return name, known
}

func (n *incarnationNames) replace(sessions []contracts.SessionInfo) {
	names := make(map[string]string, len(sessions))
	for index := range sessions {
		if sessions[index].Incarnation != "" {
			names[sessions[index].Incarnation] = sessions[index].Name
		}
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	n.names = names
}
