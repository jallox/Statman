package logger

import (
	"log/slog"
	"os"
	"strings"
)

type Options struct {
	Level  string
	Format string
}

func New(opts Options) *slog.Logger {
	handlerOpts := &slog.HandlerOptions{Level: parseLevel(opts.Level)}
	var handler slog.Handler
	if strings.EqualFold(opts.Format, "text") {
		handler = slog.NewTextHandler(os.Stdout, handlerOpts)
	} else {
		handler = slog.NewJSONHandler(os.Stdout, handlerOpts)
	}
	return slog.New(handler)
}

func WithRequestID(base *slog.Logger, requestID string) *slog.Logger {
	return base.With(slog.String("request_id", requestID))
}

func WithMonitorID(base *slog.Logger, monitorID string) *slog.Logger {
	return base.With(slog.String("monitor_id", monitorID))
}

func parseLevel(level string) slog.Level {
	switch strings.ToLower(strings.TrimSpace(level)) {
	case "debug":
		return slog.LevelDebug
	case "warn":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}
