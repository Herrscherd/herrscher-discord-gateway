package discord

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
)

var errStoreLocked = errors.New("the state file cannot be read, so it is kept untouched and changes are refused")

type allowStore struct {
	mu     sync.Mutex
	locked error

	Global []string `json:"global"`
}

func newAllowStore(path string, log *slog.Logger) *allowStore {
	store := &allowStore{}
	if err := loadStoreFile(path, store); err != nil {
		store.Global = nil
		store.locked = fmt.Errorf("%w: %w", errStoreLocked, err)
		log.Warn("allow store unreadable or corrupt, access is refused until the file is repaired", "path", path, "err", err)
	}
	return store
}

func loadStoreFile(path string, dst any) error {
	data, err := os.ReadFile(filepath.Clean(path))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	return json.Unmarshal(data, dst)
}

func writeAtomic(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".tmp")
	if err != nil {
		return err
	}
	if err := writeTemp(tmp, data); err != nil {
		return errors.Join(err, removeTemp(tmp.Name()))
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return errors.Join(err, removeTemp(tmp.Name()))
	}
	return nil
}

const privateFileMode = 0o600

func writeTemp(tmp *os.File, data []byte) error {
	if err := tmp.Chmod(privateFileMode); err != nil {
		return errors.Join(err, tmp.Close())
	}
	if _, err := tmp.Write(data); err != nil {
		return errors.Join(err, tmp.Close())
	}
	return tmp.Close()
}

func removeTemp(name string) error {
	if err := os.Remove(name); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

func (s *allowStore) Allowed(user string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.locked != nil {
		return false
	}
	if len(s.Global) == 0 {
		return true
	}
	return contains(s.Global, user)
}

func contains(xs []string, item string) bool {
	for _, v := range xs {
		if v == item {
			return true
		}
	}
	return false
}
