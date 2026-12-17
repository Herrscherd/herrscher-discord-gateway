package discord

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
)

func TestRememberProjectLeavesMemoryUnchangedWhenTheWriteFails(t *testing.T) {
	store := newBindStore(filepath.Join(t.TempDir(), "router.json"), testLog())
	store.write = func(string, []byte) error { return errors.New("disk full") }

	if _, err := store.RememberProject("c1", "herrscher"); err == nil {
		t.Fatal("RememberProject returned no error for a failed write")
	}
	if got := store.Repo("c1"); got != "" {
		t.Fatalf("Repo(c1) = %q after a failed write, want the memory rolled back", got)
	}

	store.write = func(string, []byte) error { return nil }
	fresh, err := store.RememberProject("c1", "herrscher")
	if err != nil {
		t.Fatalf("RememberProject after recovery: %v", err)
	}
	if !fresh {
		t.Fatal("the retried pick is not fresh, so the playbook would never be armed")
	}
}

func TestProjectPickWhoseSaveFailsArmsThePlaybookOnceTheRetrySucceeds(t *testing.T) {
	r, ctrl, _, _ := newTestRouterRendering(t)
	r.onMessage(context.Background(), ownerPing("fix the login bug"))
	name := ctrl.created[0].Name
	registerIncarnation(ctrl, name, "c1", "inc-c1")

	r.binds.write = func(string, []byte) error { return errors.New("disk full") }
	r.sinks.at("c1").handle(projectEvent("herrscher", "inc-c1"))

	r.binds.write = func(string, []byte) error { return nil }
	r.sinks.at("c1").handle(projectEvent("herrscher", "inc-c1"))

	second := ownerPing("now the tests")
	second.ID = "m2"
	r.onMessage(context.Background(), second)
	if got := ctrl.submitted[name][1].Context.Playbook; got != "pr-job" {
		t.Fatalf("turn after the retried pick playbook = %q, want the playbook armed by the retry", got)
	}
}

func TestPlaybookIsForgottenWhenItsRoomIsDeleted(t *testing.T) {
	r, ctrl, _ := newTestRouter(t)
	r.onMessage(context.Background(), ownerPing("fix the login bug"))
	name := ctrl.created[0].Name
	registerIncarnation(ctrl, name, "c1", "inc-c1")
	r.sinks.at("c1").handle(projectEvent("herrscher", "inc-c1"))

	r.onChannelGone(context.Background(), "c1")

	if r.sinks.turns.takePlaybook(name) {
		t.Fatal("the playbook of a deleted room's session survived the deletion")
	}
}

func TestPlaybookIsForgottenWhenItsSessionIsGone(t *testing.T) {
	r, ctrl, _ := newTestRouter(t)
	r.onMessage(context.Background(), ownerPing("fix the login bug"))
	name := ctrl.created[0].Name
	registerIncarnation(ctrl, name, "c1", "inc-c1")
	r.sinks.at("c1").handle(projectEvent("herrscher", "inc-c1"))

	delete(ctrl.live, name)
	second := ownerPing("now the tests")
	second.ID = "m2"
	r.onMessage(context.Background(), second)

	if r.sinks.turns.takePlaybook(name) {
		t.Fatal("the playbook of a gone session survived its unbinding")
	}
}

func TestRememberProjectRestoresTheEarlierProjectWhenTheWriteFails(t *testing.T) {
	store := newBindStore(filepath.Join(t.TempDir(), "router.json"), testLog())
	if _, err := store.RememberProject("c1", "autre"); err != nil {
		t.Fatalf("RememberProject(autre): %v", err)
	}

	store.write = func(string, []byte) error { return errors.New("disk full") }
	if _, err := store.RememberProject("c1", "herrscher"); err == nil {
		t.Fatal("RememberProject returned no error for a failed write")
	}

	if got, want := store.Repo("c1"), projectValue("autre"); got != want {
		t.Fatalf("Repo(c1) = %q after a failed write, want the earlier project %q", got, want)
	}
}
