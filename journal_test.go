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

func TestErrorLogStopsAtTheDepthLimit(t *testing.T) {
	var err error = errors.New("root")
	for range maxErrorChainDepth + 4 {
		err = fmt.Errorf("wrap: %w", err)
	}
	var logs bytes.Buffer
	bufferLog(&logs).Warn("probe", "err", errorLog(err))
	if got := strings.Count(logs.String(), "*fmt.wrapError"); got != maxErrorChainDepth {
		t.Fatalf("journal lists %d wrappers, want %d", got, maxErrorChainDepth)
	}
}
