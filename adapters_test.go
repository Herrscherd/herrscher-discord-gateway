package discord

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/dctl"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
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

func TestPlatformReadKeepsEachFieldAndSkipsOperatorPosts(t *testing.T) {
	body, err := json.Marshal([]map[string]any{
		{"id": "3", "channel_id": "c1", "content": "note" + operatorOnlyMark, "author": map[string]any{"id": "self", "bot": true}},
		{"id": "2", "channel_id": "c1", "content": "b", "author": map[string]any{"id": "bot", "username": "robot", "bot": true}},
		{
			"id": "1", "channel_id": "c1", "content": "a", "author": map[string]any{"id": "u1", "username": "alice"},
			"attachments": []map[string]any{{"filename": "f.txt", "url": "http://files.invalid/f", "content_type": "text/plain", "size": 7}},
		},
	})
	requireNoError(t, err)
	p := &Platform{selfID: "self", bots: newVoiceBots(clientOn(jsonReply(string(body))))}

	got, err := p.Read(context.Background(), "c1", 100, "")
	requireNoError(t, err)
	want := []gateway.Message{
		{
			ID: "1", ChannelID: "c1", Content: "a", AuthorID: "u1", AuthorName: "alice",
			Attachments: []contracts.Attachment{{Filename: "f.txt", URL: "http://files.invalid/f", ContentType: "text/plain", Size: 7}},
		},
		{ID: "2", ChannelID: "c1", Content: "b", AuthorID: "bot", AuthorName: "robot", AuthorBot: true, Attachments: []contracts.Attachment{}},
	}
	if gotText, wantText := fmt.Sprintf("%+v", got), fmt.Sprintf("%+v", want); gotText != wantText {
		t.Fatalf("Read = %s, want %s", gotText, wantText)
	}
}
