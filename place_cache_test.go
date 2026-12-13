package discord

import (
	"context"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Herrscherd/dctl"
)

type placeAPI struct {
	channelReads atomic.Int32
	guildReads   atomic.Int32
	guildStatus  int
}

func (a *placeAPI) client() discordClient {
	return discordClient{dctl.New("token", "c1", dctl.WithHTTPClient(&http.Client{Transport: answersWith(a.answer)}))}
}

func (a *placeAPI) answer(r *http.Request) (*http.Response, error) {
	switch {
	case strings.Contains(r.URL.Path, "/channels/ch2"):
		a.channelReads.Add(1)
		return placeReply(r, http.StatusOK, `{"id":"ch2","name":"salon-deux","guild_id":"g2"}`), nil
	case strings.Contains(r.URL.Path, "/channels/"):
		a.channelReads.Add(1)
		return placeReply(r, http.StatusOK, `{"id":"ch1","name":"general","guild_id":"g1"}`), nil
	case strings.Contains(r.URL.Path, "/users/@me/guilds"):
		a.guildReads.Add(1)
		if a.guildStatus != 0 {
			return placeReply(r, a.guildStatus, `{"message":"boom","code":0}`), nil
		}
		return placeReply(r, http.StatusOK, `[{"id":"g1","name":"herrscher"},{"id":"g2","name":"autre"}]`), nil
	}
	return placeReply(r, http.StatusNotFound, `{"message":"404: Not Found","code":0}`), nil
}

func placeReply(r *http.Request, status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Status: http.StatusText(status), Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body)), Request: r}
}

func clockedPlaceCache(clock *time.Time) *placeCache {
	cache := newPlaceCache()
	cache.now = func() time.Time { return *clock }
	return cache
}

func TestPlaceNamesAreReadOnceWithinTheTTL(t *testing.T) {
	api := &placeAPI{}
	clock := time.Unix(1_000_000, 0)
	cache := clockedPlaceCache(&clock)
	want := placeNames{server: "herrscher", room: "general"}

	for range 3 {
		got, err := cache.names(context.Background(), api.client(), "ch1")
		if err != nil || got != want {
			t.Fatalf("names = %+v, %v; want %+v", got, err, want)
		}
	}
	if api.channelReads.Load() != 1 || api.guildReads.Load() != 1 {
		t.Fatalf("reads = channel %d, guilds %d; want 1 and 1", api.channelReads.Load(), api.guildReads.Load())
	}

	clock = clock.Add(placeTTL + time.Second)
	if _, err := cache.names(context.Background(), api.client(), "ch1"); err != nil {
		t.Fatal(err)
	}
	if api.channelReads.Load() != 2 || api.guildReads.Load() != 2 {
		t.Fatalf("after the TTL, reads = channel %d, guilds %d; want 2 and 2", api.channelReads.Load(), api.guildReads.Load())
	}
}

func TestOneGuildListServesEveryServerTheBotSees(t *testing.T) {
	api := &placeAPI{}
	clock := time.Unix(1_000_000, 0)
	cache := clockedPlaceCache(&clock)

	first, err := cache.names(context.Background(), api.client(), "ch1")
	if err != nil {
		t.Fatal(err)
	}
	second, err := cache.names(context.Background(), api.client(), "ch2")
	if err != nil {
		t.Fatal(err)
	}
	if first.server != "herrscher" || second != (placeNames{server: "autre", room: "salon-deux"}) {
		t.Fatalf("names = %+v and %+v", first, second)
	}
	if api.guildReads.Load() != 1 {
		t.Fatalf("guild reads = %d, want 1 for both servers", api.guildReads.Load())
	}
}

func TestAFailedServerReadKeepsTheRoomName(t *testing.T) {
	api := &placeAPI{guildStatus: http.StatusInternalServerError}
	clock := time.Unix(1_000_000, 0)
	cache := clockedPlaceCache(&clock)

	got, err := cache.names(context.Background(), api.client(), "ch1")
	if err == nil {
		t.Fatal("names returned no error for a failed guild read")
	}
	if got != (placeNames{room: "general"}) {
		t.Fatalf("names = %+v, want the room name kept without the server", got)
	}
}

func TestPlaceNamesAreSafeForConcurrentReads(t *testing.T) {
	api := &placeAPI{}
	cache := newPlaceCache()
	var wg sync.WaitGroup
	for range 16 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if got, err := cache.names(context.Background(), api.client(), "ch1"); err != nil || got.room != "general" {
				t.Errorf("names = %+v, %v", got, err)
			}
		}()
	}
	wg.Wait()
}
