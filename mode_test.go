package discord

import (
	"testing"
)

func TestAThreadInheritsItsChannelsMode(t *testing.T) {
	r, _ := newGuildRouter(t, nil)
	if err := r.binds.SetMode("c1", ambientMode); err != nil {
		t.Fatal(err)
	}
	if err := r.binds.BindThread("t1", "t1", "c1", "ch-t1"); err != nil {
		t.Fatal(err)
	}

	if got := r.mode("t1", "c1"); got != ambientMode {
		t.Fatalf("mode(t1) = %q, want the parent's %q", got, ambientMode)
	}
	if got := r.mode("c9", ""); got != normalMode {
		t.Fatalf("mode(c9) = %q, want %q for a room nobody configured", got, normalMode)
	}
}
