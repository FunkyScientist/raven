package queue

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
)

// SessionCleanupArgs deletes expired sessions, challenges and old login attempts.
type SessionCleanupArgs struct{}

func (SessionCleanupArgs) Kind() string { return "session_cleanup" }

type SessionCleanupWorker struct {
	river.WorkerDefaults[SessionCleanupArgs]
	Pool *pgxpool.Pool
}

func (w *SessionCleanupWorker) Work(ctx context.Context, _ *river.Job[SessionCleanupArgs]) error {
	_, err := w.Pool.Exec(ctx, `
		DELETE FROM sessions WHERE expires_at < now() OR last_seen_at < now() - interval '24 hours';
		DELETE FROM webauthn_challenges WHERE expires_at < now();
		DELETE FROM login_attempts WHERE at < now() - interval '7 days';`)
	return err
}
