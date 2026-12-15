package discord

import (
	"errors"
	"fmt"
	"log/slog"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

const maxErrorChainDepth = 8

type errorChain struct {
	types []string
	code  string
}

func errorLog(err error) slog.Value {
	var chain errorChain
	chain.visit(err)
	fields := []slog.Attr{slog.String("types", strings.Join(chain.types, " > "))}
	if chain.code != "" {
		fields = append(fields, slog.String("code", chain.code))
	}
	return slog.GroupValue(fields...)
}

func (c *errorChain) visit(err error) {
	if err == nil || len(c.types) >= maxErrorChainDepth {
		return
	}
	c.types = append(c.types, fmt.Sprintf("%T", err))
	if c.code == "" {
		if noticed, ok := errors.AsType[contracts.NoticeError](err); ok {
			c.code = noticed.Notice().Code.Key()
		}
	}
	switch wrapped := err.(type) {
	case interface{ Unwrap() error }:
		c.visit(wrapped.Unwrap())
	case interface{ Unwrap() []error }:
		for _, child := range wrapped.Unwrap() {
			c.visit(child)
		}
	}
}
