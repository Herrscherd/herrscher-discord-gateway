package discord

import (
	"errors"
	"fmt"
	"log/slog"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func errorLog(err error) slog.Attr {
	fields := []any{"type", fmt.Sprintf("%T", err)}
	if noticed, ok := errors.AsType[contracts.NoticeError](err); ok {
		fields = append(fields, "code", noticed.Notice().Code.Key())
	}
	return slog.Group("err", fields...)
}
