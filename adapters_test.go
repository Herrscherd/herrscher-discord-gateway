package discord

import (
	"context"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/dctl"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func jsonReply(body string) roundTripFunc {
	return func(req *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(body)),
			Request:    req,
		}, nil
	}
}

func clientOn(rt http.RoundTripper) *dctl.Client {
	return dctl.New("t", "chan", dctl.WithHTTPClient(&http.Client{Transport: rt}))
}

func TestPlatformStillReadsAnUnboundChannel(t *testing.T) {
	p := &Platform{
		binds: newBindStore(filepath.Join(t.TempDir(), "router.json"), testLog()),
		bots:  newVoiceBots(clientOn(jsonReply(`[{"id":"1","channel_id":"c9","content":"x","author":{"id":"u1"}}]`))),
	}

	msgs, err := p.Read(context.Background(), "c9", 100, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(msgs) != 1 {
		t.Fatalf("Read returned %d messages for an unbound channel, want 1", len(msgs))
	}
}
