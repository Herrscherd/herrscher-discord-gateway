package discord

import (
	"errors"
	"fmt"
	"log/slog"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

const maxErrorChainDepth = 8

func errorLog(err error) slog.Value {
	var types []string
	var code string
	for depth := 0; err != nil && depth < maxErrorChainDepth; depth++ {
		types = append(types, fmt.Sprintf("%T", err))
		if code == "" {
			if noticed, ok := errors.AsType[contracts.NoticeError](err); ok {
				code = noticed.Notice().Code.Key()
			}
		}
		err = errors.Unwrap(err)
	}
	fields := []slog.Attr{slog.String("types", strings.Join(types, " > "))}
	if code != "" {
		fields = append(fields, slog.String("code", code))
	}
	return slog.GroupValue(fields...)
}
