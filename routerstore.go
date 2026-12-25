package discord

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"maps"
	"sort"
	"sync"
)

type bindStore struct {
	mu      sync.Mutex
	writeMu sync.Mutex
	path    string
	locked  error
	write   func(path string, data []byte) error

	Channels           map[string]string      `json:"channels"`
	Threads            map[string]bool        `json:"threads,omitempty"`
	Levels             map[string]verbosity   `json:"levels,omitempty"`
	Modes              map[string]channelMode `json:"modes,omitempty"`
	Repos              map[string]string      `json:"repos,omitempty"`
	Parents            map[string]string      `json:"parents,omitempty"`
	Openers            map[string]string      `json:"openers,omitempty"`
	OpenerIncarnations map[string]string      `json:"openerIncarnations,omitempty"`

	people map[string]map[string]map[string]bool
}

func newBindStore(path string, log *slog.Logger) *bindStore {
	store := &bindStore{path: path, write: writeAtomic}
	if err := loadStoreFile(path, store); err != nil {
		store.resetMaps()
		store.locked = fmt.Errorf("%w: %w", errStoreLocked, err)
		log.Warn("bind store unreadable or corrupt, binding is refused until the file is repaired", "path", path, "err", err)
	}
	store.ensureMaps()
	store.dropUnknownWords()
	return store
}

func (s *bindStore) resetMaps() {
	s.Channels, s.Threads, s.Levels = make(map[string]string), make(map[string]bool), make(map[string]verbosity)
	s.Modes, s.Repos, s.Parents = make(map[string]channelMode), make(map[string]string), make(map[string]string)
	s.Openers = make(map[string]string)
	s.OpenerIncarnations = make(map[string]string)
}

func (s *bindStore) ensureMaps() {
	if s.Channels == nil {
		s.Channels = make(map[string]string)
	}
	if s.Threads == nil {
		s.Threads = make(map[string]bool)
	}
	if s.Levels == nil {
		s.Levels = make(map[string]verbosity)
	}
	if s.Modes == nil {
		s.Modes = make(map[string]channelMode)
	}
	if s.Repos == nil {
		s.Repos = make(map[string]string)
	}
	if s.Parents == nil {
		s.Parents = make(map[string]string)
	}
	if s.Openers == nil {
		s.Openers = make(map[string]string)
	}
	if s.OpenerIncarnations == nil {
		s.OpenerIncarnations = make(map[string]string)
	}
}

func (s *bindStore) dropUnknownWords() {
	maps.DeleteFunc(s.Levels, func(_ string, level verbosity) bool { return !level.isSet() })
	maps.DeleteFunc(s.Modes, func(_ string, mode channelMode) bool { return !mode.isSet() })
}

func (s *bindStore) persist(mutate func()) error {
	return s.persistUndoable(func() func() {
		mutate()
		return func() {}
	})
}

func (s *bindStore) persistUndoable(mutate func() (undo func())) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	s.mu.Lock()
	if s.locked != nil {
		s.mu.Unlock()
		return s.locked
	}
	undo := mutate()
	data, err := json.MarshalIndent(s, "", "  ")
	s.mu.Unlock()
	if err == nil {
		err = s.write(s.path, data)
	}
	if err != nil {
		s.mu.Lock()
		undo()
		s.mu.Unlock()
	}
	return err
}

func (s *bindStore) Session(channel string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.Channels[channel]
}

func (s *bindStore) SessionsIn(conv string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []string
	for slot, session := range s.Channels {
		if convOfSlot(slot) == conv {
			out = append(out, session)
		}
	}
	sort.Strings(out)
	return out
}

func (s *bindStore) Parent(conv string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.Parents[conv]
}

func (s *bindStore) Level(channel string) verbosity {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.Levels[channel]
}

func (s *bindStore) SetLevel(channel string, level verbosity) error {
	return s.persist(func() {
		if !level.isSet() {
			delete(s.Levels, channel)
			return
		}
		s.Levels[channel] = level
	})
}

func (s *bindStore) Mode(channel string) channelMode {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.Modes[channel]
}

func (s *bindStore) channelsInMode(mode channelMode) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var channels []string
	for channel, stored := range s.Modes {
		if stored == mode {
			channels = append(channels, channel)
		}
	}
	sort.Strings(channels)
	return channels
}

func (s *bindStore) SetMode(channel string, mode channelMode) error {
	return s.persist(func() {
		if !mode.isSet() {
			delete(s.Modes, channel)
			return
		}
		s.Modes[channel] = mode
	})
}

func (s *bindStore) Repo(channel string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.Repos[channel]
}

func (s *bindStore) SetRepo(channel, value string) error {
	return s.persist(func() {
		if value == "" {
			delete(s.Repos, channel)
			return
		}
		s.Repos[channel] = value
	})
}

func (s *bindStore) RememberProject(channel, project string) (bool, error) {
	room := s.repoParent(channel)
	fresh := false
	err := s.persistUndoable(func() func() {
		previous, known := s.Repos[room]
		fresh = previous == ""
		s.Repos[room] = projectValue(project)
		return func() {
			if known {
				s.Repos[room] = previous
				return
			}
			delete(s.Repos, room)
		}
	})
	return fresh, err
}

func (s *bindStore) repoParent(channel string) string {
	if s.IsThread(channel) {
		if parent := s.Parent(channel); parent != "" {
			return parent
		}
	}
	return channel
}

func (s *bindStore) Opener(session, incarnation string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if incarnation == "" || s.OpenerIncarnations[session] != incarnation {
		return ""
	}
	return s.Openers[session]
}

func (s *bindStore) SetOpener(session, incarnation, userID string) error {
	return s.persist(func() {
		if userID == "" {
			delete(s.Openers, session)
			delete(s.OpenerIncarnations, session)
			return
		}
		s.Openers[session] = userID
		s.OpenerIncarnations[session] = incarnation
	})
}

func (s *bindStore) IsThread(channel string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.Threads[channel]
}

func (s *bindStore) MarkThread(conv, parent string) error {
	return s.persist(func() {
		s.Threads[conv] = true
		if parent != "" {
			s.Parents[conv] = parent
		}
	})
}

func (s *bindStore) Bind(channel, session string) error {
	return s.persist(func() { s.Channels[channel] = session })
}

func (s *bindStore) BindThread(slot, conv, parent, session string) error {
	return s.persist(func() {
		s.Channels[slot] = session
		s.Threads[conv] = true
		if parent != "" {
			s.Parents[conv] = parent
		}
	})
}

func (s *bindStore) Children(parent string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []string
	for child, p := range s.Parents {
		if p == parent {
			out = append(out, child)
		}
	}
	return out
}

func (s *bindStore) Forget(channel string) error {
	return s.persist(func() {
		s.dropSlotsLocked(func(slot string) bool { return convOfSlot(slot) == channel })
		delete(s.Threads, channel)
		delete(s.Levels, channel)
		delete(s.Modes, channel)
		delete(s.Repos, channel)
		delete(s.Parents, channel)
	})
}

func (s *bindStore) Unbind(channel string) error {
	return s.persist(func() {
		s.dropSlotsLocked(func(slot string) bool { return slot == channel })
	})
}

type salonLink struct {
	session string
	conv    string
}

func (s *bindStore) dropSlotsLocked(match func(slot string) bool) {
	released := make(map[salonLink]bool)
	for slot, session := range s.Channels {
		if match(slot) {
			delete(s.Channels, slot)
			released[salonLink{session: session, conv: convOfSlot(slot)}] = true
		}
	}
	for link := range released {
		if !s.isBoundLocked(link.session) {
			delete(s.Openers, link.session)
			delete(s.OpenerIncarnations, link.session)
			delete(s.people, link.session)
			continue
		}
		if !s.isSalonBoundLocked(link) {
			s.forgetSalonLocked(link)
		}
	}
}

func (s *bindStore) isBoundLocked(session string) bool {
	for _, bound := range s.Channels {
		if bound == session {
			return true
		}
	}
	return false
}

func (s *bindStore) isSalonBoundLocked(link salonLink) bool {
	for slot, bound := range s.Channels {
		if bound == link.session && convOfSlot(slot) == link.conv {
			return true
		}
	}
	return false
}

func (s *bindStore) forgetSalonLocked(link salonLink) {
	for user, salons := range s.people[link.session] {
		delete(salons, link.conv)
		if len(salons) == 0 {
			delete(s.people[link.session], user)
		}
	}
}

func (s *bindStore) NoteParticipant(session, conv, userID string) {
	if session == "" || userID == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.people == nil {
		s.people = make(map[string]map[string]map[string]bool)
	}
	if s.people[session] == nil {
		s.people[session] = make(map[string]map[string]bool)
	}
	if s.people[session][userID] == nil {
		s.people[session][userID] = make(map[string]bool)
	}
	s.people[session][userID][convOfSlot(conv)] = true
}

func (s *bindStore) Participant(session, userID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.people[session][userID]) > 0
}

func (s *bindStore) VoicedIn(channel string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	seen := make(map[string]bool)
	var out []string
	for slot := range s.Channels {
		conv := convOfSlot(slot)
		addr := addressOf(conv)
		if addr.channel != channel || addr.agent == "" || seen[conv] {
			continue
		}
		seen[conv] = true
		out = append(out, conv)
	}
	sort.Strings(out)
	return out
}
