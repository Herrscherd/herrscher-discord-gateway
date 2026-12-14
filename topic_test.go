package discord

import (
	"strings"
	"testing"
)

func TestWantsThread(t *testing.T) {
	yes := []string{
		"ouvre un thread pour ça",
		"fais ça dans un fil stp",
		"règle ça en privé",
		"en prive et tu me dis",
		"Thread please",
	}
	no := []string{
		"corrige le bug de connexion",
		"regarde le profil de l'utilisateur",
		"le fichier threads.go est à revoir",
		"privée sur la page",
	}
	for _, s := range yes {
		if !wantsThread(s) {
			t.Errorf("wantsThread(%q) = false, want true", s)
		}
	}
	for _, s := range no {
		if wantsThread(s) {
			t.Errorf("wantsThread(%q) = true, want false", s)
		}
	}
}

func TestThreadName(t *testing.T) {
	texts := testMessages()
	if got := threadName(texts, "<@123> répare le  webhook   stp"); got != "répare le webhook stp" {
		t.Fatalf("threadName = %q, want the mention stripped and spaces collapsed", got)
	}
	if got := threadName(texts, "<@123>"); got != "session" {
		t.Fatalf("threadName = %q, want the catalogue fallback rather than an empty name", got)
	}
	long := strings.Repeat("é", 200)
	got := []rune(threadName(texts, long))
	if len(got) > threadNameMax {
		t.Fatalf("threadName length = %d runes, want <= %d (Discord rejects longer)", len(got), threadNameMax)
	}
}
