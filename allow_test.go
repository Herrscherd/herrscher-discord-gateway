package discord

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAllowEmptyListAllowsEveryone(t *testing.T) {
	s := newAllowStore(filepath.Join(t.TempDir(), "a.json"), testLog())
	if !s.Allowed("anyone") {
		t.Fatal("empty allowlist should allow everyone")
	}
}

func TestAllowReadsTheGlobalListFromFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.json")
	if err := os.WriteFile(path, []byte(`{"global":["u1"]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	s := newAllowStore(path, testLog())
	if s.Allowed("u2") {
		t.Fatal("non-empty allowlist should reject unlisted users")
	}
	if !s.Allowed("u1") {
		t.Fatal("listed user should be allowed")
	}
}

func TestAllowIgnoresPerSessionEntriesFromOldFiles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.json")
	legacy := `{"global":["u1"],"session":{"demo":["u2"]}}`
	if err := os.WriteFile(path, []byte(legacy), 0o600); err != nil {
		t.Fatal(err)
	}
	s := newAllowStore(path, testLog())
	if !s.Allowed("u1") {
		t.Fatal("global entry of an old file should still allow its user")
	}
	if s.Allowed("u2") {
		t.Fatal("a per-session entry of an old file must grant nothing, the global list decides")
	}
}

func TestAllowOldFileWithOnlySessionEntriesAllowsEveryone(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.json")
	if err := os.WriteFile(path, []byte(`{"session":{"demo":["u2"]}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if !newAllowStore(path, testLog()).Allowed("anyone") {
		t.Fatal("an old file without global entries should keep the empty-list bootstrap")
	}
}

func TestAllowRefusesEveryoneOnCorruptFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	s := newAllowStore(path, testLog())
	if s.Allowed("anyone") {
		t.Fatal("a corrupt allow store must refuse access, not open it to everyone")
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "{not json" {
		t.Fatalf("a corrupt file must be kept untouched, now %q (%v)", data, err)
	}
}

func TestAllowRefusesEveryoneOnUnreadableFile(t *testing.T) {
	path := t.TempDir()
	if s := newAllowStore(path, testLog()); s.Allowed("anyone") {
		t.Fatal("an unreadable allow store must refuse access")
	}
}
