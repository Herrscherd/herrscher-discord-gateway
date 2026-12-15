package discord

import (
	"errors"
	"fmt"
	"log/slog"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func errorLog(err error) slog.Value {
	fields := []slog.Attr{slog.String("type", fmt.Sprintf("%T", err))}
	if noticed, ok := errors.AsType[contracts.NoticeError](err); ok {
		fields = append(fields, slog.String("code", noticed.Notice().Code.Key()))
	}
	return slog.GroupValue(fields...)
}
