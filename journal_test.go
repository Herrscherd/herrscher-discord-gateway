package discord

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestErrorLogKeepsTheTypeAndTheCodeNotTheText(t *testing.T) {
	const secret = "core-socket-secret"
	var logs bytes.Buffer
	bufferLog(&logs).Warn("probe", "err", errorLog(errors.New(secret)))
	if strings.Contains(logs.String(), secret) {
		t.Fatalf("journal = %q, want no error text", logs.String())
	}
	if !strings.Contains(logs.String(), "err.types=") {
		t.Fatalf("journal = %q, want the error types", logs.String())
	}
	logs.Reset()
	bufferLog(&logs).Warn("probe", "err", errorLog(contracts.AccessRefused(secret)))
	if strings.Contains(logs.String(), secret) || !strings.Contains(logs.String(), "err.code=") {
		t.Fatalf("journal = %q, want the code and no reason", logs.String())
	}
}

func TestErrorLogWalksTheChainToTheNotice(t *testing.T) {
	const secret = "wrapped-secret"
	wrapped := fmt.Errorf("outer: %w", fmt.Errorf("middle: %w", contracts.AccessRefused(secret)))
	var logs bytes.Buffer
	bufferLog(&logs).Warn("probe", "err", errorLog(wrapped))
	out := logs.String()
	if strings.Contains(out, secret) {
		t.Fatalf("journal = %q, want no error text", out)
	}
	if strings.Count(out, "*fmt.wrapError") != 2 {
		t.Fatalf("journal = %q, want both wrappers in the types chain", out)
	}
	if !strings.Contains(out, "err.code=") {
		t.Fatalf("journal = %q, want the code found below the wrappers", out)
	}
}

func TestErrorLogDescendsIntoJoinedErrors(t *testing.T) {
	joined := errors.Join(errors.New("first"), fmt.Errorf("second: %w", errors.New("deep")))
	var logs bytes.Buffer
	bufferLog(&logs).Warn("probe", "err", errorLog(joined))
	out := logs.String()
	if !strings.Contains(out, "*errors.joinError > *errors.errorString > *fmt.wrapError") {
		t.Fatalf("journal = %q, want the joined branch walked down to its wrapper", out)
	}
	if strings.Contains(out, "first") || strings.Contains(out, "deep") {
		t.Fatalf("journal = %q, want no error text", out)
	}
}

func TestErrorLogCapsAJoinAtTheDepthLimit(t *testing.T) {
	children := make([]error, maxErrorChainDepth+5)
	for i := range children {
		children[i] = errors.New("child")
	}
	var logs bytes.Buffer
	bufferLog(&logs).Warn("probe", "err", errorLog(errors.Join(children...)))
	if got := strings.Count(logs.String(), "*errors.errorString"); got != maxErrorChainDepth-1 {
		t.Fatalf("journal lists %d leaves, want %d", got, maxErrorChainDepth-1)
	}
}

func TestErrorLogStopsAtTheDepthLimit(t *testing.T) {
	err := errors.New("root")
	for range maxErrorChainDepth + 4 {
		err = fmt.Errorf("wrap: %w", err)
	}
	var logs bytes.Buffer
	bufferLog(&logs).Warn("probe", "err", errorLog(err))
	if got := strings.Count(logs.String(), "*fmt.wrapError"); got != maxErrorChainDepth {
		t.Fatalf("journal lists %d wrappers, want %d", got, maxErrorChainDepth)
	}
}
