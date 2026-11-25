// Package queue sets up River and its jobs.
package queue

import (
	"context"
	"log/slog"
	"math/rand/v2"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivertype"

	"github.com/FunkyScientist/raven/internal/db"
)

const (
	QueueDeliver     = "deliver"
	QueueMaintenance = river.QueueDefault
)

type Client = river.Client[pgx.Tx]

type Options struct {
	Pool    *pgxpool.Pool
	Log     *slog.Logger
	Workers int
	// Register adds feature workers and periodic jobs.
	Register func(w *river.Workers) []*river.PeriodicJob
}

func New(o Options) (*Client, error) {
	workers := river.NewWorkers()
	river.AddWorker(workers, &SessionCleanupWorker{Pool: o.Pool})

	periodic := []*river.PeriodicJob{
		river.NewPeriodicJob(river.PeriodicInterval(time.Hour),
			func() (river.JobArgs, *river.InsertOpts) { return SessionCleanupArgs{}, nil },
			&river.PeriodicJobOpts{RunOnStart: true}),
	}
	if o.Register != nil {
		periodic = append(periodic, o.Register(workers)...)
	}

	return river.NewClient(riverpgxv5.New(o.Pool), &river.Config{
		Schema: db.RiverSchema,
		Logger: slog.New(minLevel{o.Log.With("component", "river").Handler(), slog.LevelWarn}),
		Queues: map[string]river.QueueConfig{
			QueueMaintenance: {MaxWorkers: 4},
			QueueDeliver:     {MaxWorkers: o.Workers},
		},
		Workers:      workers,
		PeriodicJobs: periodic,
		MaxAttempts:  8,
		RetryPolicy:  &RetryPolicy{},
	})
}

// RetryPolicy: 2^n seconds with jitter, capped at 10 minutes.
type RetryPolicy struct{}

func (RetryPolicy) NextRetry(job *rivertype.JobRow) time.Time {
	return time.Now().Add(Backoff(job.Attempt))
}

// Backoff returns 2^n seconds with 20% jitter, capped at 10 minutes.
func Backoff(attempt int) time.Duration {
	if attempt < 1 {
		attempt = 1
	}
	d := time.Duration(1<<min(attempt, 10)) * time.Second
	if d > 10*time.Minute {
		d = 10 * time.Minute
	}
	j := time.Duration(rand.Int64N(int64(d)/5*2+1)) - d/5
	return d + j
}

// minLevel drops records below a level (River logs routine job counts at info).
type minLevel struct {
	slog.Handler
	min slog.Level
}

func (h minLevel) Enabled(ctx context.Context, l slog.Level) bool {
	return l >= h.min && h.Handler.Enabled(ctx, l)
}
func (h minLevel) WithAttrs(a []slog.Attr) slog.Handler {
	return minLevel{h.Handler.WithAttrs(a), h.min}
}
func (h minLevel) WithGroup(n string) slog.Handler { return minLevel{h.Handler.WithGroup(n), h.min} }
