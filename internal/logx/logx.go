// Package logx sets up slog with secret redaction.
package logx

import (
	"io"
	"log/slog"
	"strings"
)

var redacted = map[string]bool{
	"password": true, "secret": true, "client_secret": true, "token": true,
	"api_key": true, "key": true, "webhook_url": true, "authorization": true,
	"cookie": true, "session": true, "master_key": true, "bot_token": true,
}

func New(w io.Writer, level, format string) *slog.Logger {
	var lvl slog.Level
	switch strings.ToLower(level) {
	case "debug":
		lvl = slog.LevelDebug
	case "warn":
		lvl = slog.LevelWarn
	case "error":
		lvl = slog.LevelError
	default:
		lvl = slog.LevelInfo
	}
	opts := &slog.HandlerOptions{
		Level: lvl,
		ReplaceAttr: func(_ []string, a slog.Attr) slog.Attr {
			if redacted[strings.ToLower(a.Key)] {
				return slog.String(a.Key, "[redacted]")
			}
			return a
		},
	}
	if format == "text" {
		return slog.New(slog.NewTextHandler(w, opts))
	}
	return slog.New(slog.NewJSONHandler(w, opts))
}
