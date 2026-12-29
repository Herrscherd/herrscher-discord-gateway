package discord

import (
	"slices"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
)

func pausedOf(reason string) contracts.Event {
	return contracts.Event{SessionIncarnation: "inc1", Body: contracts.PausedEvent{Reason: reason}}
}

func TestPauseNoticeIsTranslatedInEachLanguage(t *testing.T) {
	for _, lang := range []i18n.Language{i18n.English, i18n.French} {
		msgs, err := newMessages(lang, testLog())
		if err != nil {
			t.Fatalf("newMessages(%v): %v", lang, err)
		}
		for _, reason := range []string{"cost", "tokens", "cohort_cost", "cohort_tokens"} {
			f := &fakeRender{}
			wiring := testWiring(f)
			wiring.base = msgs
			s := newSink(wiring, newTurnBook(), "c1", staticLevel(levelSilent))
			s.rooms.nameOf = testSessionNames
			s.handle(pausedOf(reason))

			if len(f.posts) != 1 || !strings.Contains(f.posts[0], msgs.pauseText(reason)) {
				t.Fatalf("%v/%s: posts = %v, want the translated pause notice", lang, reason, f.posts)
			}
			if strings.Contains(f.posts[0], "discord.pause") {
				t.Fatalf("%v/%s: catalog key leaked into %q", lang, reason, f.posts[0])
			}
		}
	}
}

func TestPauseNoticeNeverPostsTheRawReason(t *testing.T) {
	for _, reason := range []string{"cohort_cost", "cohort_tokens"} {
		f := &fakeRender{}
		s := quietSink(f)
		s.handle(pausedOf(reason))

		if len(f.posts) != 1 || strings.Contains(f.posts[0], reason) {
			t.Fatalf("reason %s: posts = %v, want a translated notice without the raw reason", reason, f.posts)
		}
	}
}

func TestPauseNoticeFallsBackForAnUnknownReason(t *testing.T) {
	f := &fakeRender{}
	s := quietSink(f)
	s.handle(pausedOf("budget_mystery"))

	if len(f.posts) != 1 || !strings.Contains(f.posts[0], testMessages().pauseText("")) {
		t.Fatalf("posts = %v, want the fallback pause notice", f.posts)
	}
	if strings.Contains(f.posts[0], "budget_mystery") {
		t.Fatalf("raw reason posted: %q", f.posts[0])
	}
}

func TestPauseNoticeIsNotRepeatedForTheSameReason(t *testing.T) {
	f := &fakeRender{}
	s := quietSink(f)
	s.handle(pausedOf("cost"))
	s.handle(pausedOf("cost"))

	if len(f.posts) != 1 {
		t.Fatalf("posts = %v, want the same pause announced once", f.posts)
	}
}

func TestPauseNoticeIsAnnouncedAgainAfterTheTurnEnds(t *testing.T) {
	f := &fakeRender{}
	s := quietSink(f)
	s.handle(pausedOf("cost"))
	s.handle(sessionReply("inc1", "fin"))
	s.handle(pausedOf("cost"))

	if n := countContaining(f.posts, testMessages().pauseText("cost")); n != 2 {
		t.Fatalf("posts = %v, want the pause notice announced again after the turn ended", f.posts)
	}
}

func TestPauseNoticeIsAnnouncedForAChangedReason(t *testing.T) {
	f := &fakeRender{}
	s := quietSink(f)
	s.handle(pausedOf("cost"))
	s.handle(pausedOf("tokens"))

	if len(f.posts) != 2 || !strings.Contains(f.posts[1], testMessages().pauseText("tokens")) {
		t.Fatalf("posts = %v, want the changed reason announced", f.posts)
	}
}

func TestAbandonedOpenTurnFailsItsTrigger(t *testing.T) {
	for _, quiet := range []bool{false, true} {
		f := &fakeRender{}
		r := &idRender{fakeRender: f}
		s := newSink(testWiring(r), newTurnBook(), "c1", staticLevel(levelActions))
		s.rooms.nameOf = testSessionNames
		startTurnOn(s, pendingOf("m1"))
		if quiet {
			s.turns.silence("s1")
		}
		s.handle(contracts.Event{SessionIncarnation: "inc1", Body: contracts.AbandonedEvent{MessageID: "m1"}})

		if got := r.reactedOn(testMessages().head(headFail)); !slices.Equal(got, []string{"m1"}) {
			t.Fatalf("quiet=%v: fail reactions on %v, want the fail mark on the trigger m1", quiet, got)
		}
	}
}

func countContaining(posts []string, part string) int {
	n := 0
	for _, post := range posts {
		if strings.Contains(post, part) {
			n++
		}
	}
	return n
}

func TestAbandonedQueuedTriggerGetsTheFailMark(t *testing.T) {
	f := &fakeRender{}
	r := &idRender{fakeRender: f}
	s := newSink(testWiring(r), newTurnBook(), "c1", staticLevel(levelActions))
	s.rooms.nameOf = testSessionNames
	startTurnOn(s, pendingOf("m1"))
	s.turns.queueTrigger("s1", pendingOf("m2"))
	s.handle(sessionReply("inc1", "done"))
	s.handle(contracts.Event{SessionIncarnation: "inc1", Body: contracts.AbandonedEvent{Who: "alice", Text: "text m2", MessageID: "m2"}})

	if got := r.reactedOn(testMessages().head(headFail)); !slices.Equal(got, []string{"m2"}) {
		t.Fatalf("fail reactions on %v, want the fail mark on the dropped queued trigger m2", got)
	}
}

func TestPauseNoticeIsAnnouncedOnceForSeveralUnresolvedSessions(t *testing.T) {
	f := &fakeRender{}
	s := quietSink(f)
	s.rooms.boundTo = func(string) []string { return []string{"s1", "s2", "s3"} }
	for range 3 {
		s.handle(contracts.Event{Body: contracts.PausedEvent{Reason: "cost"}})
	}

	if n := countContaining(f.posts, testMessages().pauseText("cost")); n != 1 {
		t.Fatalf("posts = %v, want one pause notice for the channel", f.posts)
	}
}

func TestPauseNoticeOfAKnownSessionIsApartFromTheChannels(t *testing.T) {
	f := &fakeRender{}
	s := quietSink(f)
	s.rooms.boundTo = func(string) []string { return []string{"s1", "s2"} }
	s.handle(contracts.Event{Body: contracts.PausedEvent{Reason: "cost"}})
	s.handle(pausedOf("cost"))

	if n := countContaining(f.posts, testMessages().pauseText("cost")); n != 2 {
		t.Fatalf("posts = %v, want one notice for the channel and one for the known session", f.posts)
	}
}

func TestPauseNoticeIsAnnouncedAgainAfterAnAbandonedTurn(t *testing.T) {
	f := &fakeRender{}
	s := quietSink(f)
	s.handle(pausedOf("cost"))
	s.handle(contracts.Event{SessionIncarnation: "inc1", Body: contracts.AbandonedEvent{}})
	s.handle(pausedOf("cost"))

	if n := countContaining(f.posts, testMessages().pauseText("cost")); n != 2 {
		t.Fatalf("posts = %v, want the pause announced again after the abandoned turn", f.posts)
	}
}
