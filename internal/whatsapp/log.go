package whatsapp

import (
	"context"
	"fmt"
	"log/slog"

	waLog "go.mau.fi/whatsmeow/util/log"
)

// slogger adapts slog to whatsmeow's logger. whatsmeow is chatty, so its
// info goes to debug.
type slogger struct{ l *slog.Logger }

func newLogger(l *slog.Logger) waLog.Logger { return slogger{l} }

func (s slogger) Errorf(msg string, args ...any) { s.l.Error(fmt.Sprintf(msg, args...)) }
func (s slogger) Warnf(msg string, args ...any)  { s.l.Warn(fmt.Sprintf(msg, args...)) }
func (s slogger) Infof(msg string, args ...any)  { s.l.Debug(fmt.Sprintf(msg, args...)) }
func (s slogger) Debugf(msg string, args ...any) {
	if s.l.Enabled(context.Background(), slog.LevelDebug-4) {
		s.l.Debug(fmt.Sprintf(msg, args...))
	}
}
func (s slogger) Sub(module string) waLog.Logger { return slogger{s.l.With("module", module)} }
