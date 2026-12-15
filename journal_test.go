package discord

import (
	"bytes"
	"errors"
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
	if !strings.Contains(logs.String(), "err.type=") {
		t.Fatalf("journal = %q, want the error type", logs.String())
	}
	logs.Reset()
	bufferLog(&logs).Warn("probe", "err", errorLog(contracts.AccessRefused(secret)))
	if strings.Contains(logs.String(), secret) || !strings.Contains(logs.String(), "err.code=") {
		t.Fatalf("journal = %q, want the code and no reason", logs.String())
	}
}
