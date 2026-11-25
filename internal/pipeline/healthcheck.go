package pipeline

import (
	"context"
	"time"

	"github.com/riverqueue/river"

	"github.com/FunkyScientist/raven/internal/core"
	"github.com/FunkyScientist/raven/internal/db/gen"
	"github.com/FunkyScientist/raven/internal/health"
	"github.com/FunkyScientist/raven/internal/jobs"
)

// default health-check intervals by kind
var defaultInterval = map[core.Kind]time.Duration{
	core.WhatsApp: time.Minute,
	core.SMTP:     15 * time.Minute,
	core.Graph:    15 * time.Minute,
	core.Discord:  30 * time.Minute,
}

func Interval(c gen.Connection) time.Duration {
	if c.HealthIntervalSeconds != nil && *c.HealthIntervalSeconds > 0 {
		return time.Duration(*c.HealthIntervalSeconds) * time.Second
	}
	if d, ok := defaultInterval[core.Kind(c.Kind)]; ok {
		return d
	}
	return 15 * time.Minute
}

// Check runs a provider health check now and updates the status machine.
func (s *Service) Check(ctx context.Context, c gen.Connection) (gen.Connection, error) {
	if !c.Enabled {
		return s.SetStatus(ctx, c.ID, health.Disabled, "turned off", 0)
	}
	if c.Status == gen.ConnectionStatusPendingLink {
		return c, nil
	}
	prov, err := s.Providers.Get(core.Kind(c.Kind))
	if err != nil {
		return c, err
	}
	conn, err := s.Connection(ctx, c)
	if err != nil {
		return s.SetStatus(ctx, c.ID, health.NeedsAction, "can't decrypt credentials; re-enter the secret", int(c.ConsecutiveFailures)+1)
	}
	cctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	checkErr := prov.HealthCheck(cctx, conn)
	st, failures := health.Next(checkErr, int(c.ConsecutiveFailures))
	reason := ""
	if checkErr != nil {
		reason = checkErr.Error()
	}
	return s.SetStatus(ctx, c.ID, st, reason, failures)
}

type HealthcheckWorker struct {
	river.WorkerDefaults[jobs.Healthcheck]
	S *Service
}

func (w *HealthcheckWorker) Work(ctx context.Context, job *river.Job[jobs.Healthcheck]) error {
	c, err := w.S.Q.GetConnection(ctx, job.Args.ConnectionID)
	if err != nil {
		return nil // deleted
	}
	_, err = w.S.Check(ctx, c)
	return err
}

// HealthSweepWorker enqueues checks for connections whose interval has elapsed.
type HealthSweepWorker struct {
	river.WorkerDefaults[jobs.HealthSweep]
	S *Service
}

func (w *HealthSweepWorker) Work(ctx context.Context, _ *river.Job[jobs.HealthSweep]) error {
	conns, err := w.S.Q.ListEnabledConnections(ctx)
	if err != nil {
		return err
	}
	for _, c := range conns {
		if c.Kind == gen.ConnectionKindWhatsapp || c.Status == gen.ConnectionStatusPendingLink {
			continue // WhatsApp health is driven by the manager
		}
		if c.LastCheckAt != nil && time.Since(*c.LastCheckAt) < Interval(c) {
			continue
		}
		if _, err := w.S.River.Insert(ctx, jobs.Healthcheck{ConnectionID: c.ID}, nil); err != nil {
			w.S.Log.Warn("enqueue healthcheck", "err", err)
		}
	}
	return nil
}

// ExpireSweepWorker marks held/pending deliveries past their alert's expiry.
type ExpireSweepWorker struct {
	river.WorkerDefaults[jobs.ExpireSweep]
	S *Service
}

func (w *ExpireSweepWorker) Work(ctx context.Context, _ *river.Job[jobs.ExpireSweep]) error {
	rows, err := w.S.Q.ExpireDeliveries(ctx)
	if err != nil {
		return err
	}
	for _, r := range rows {
		w.S.publishDelivery(gen.Delivery{ID: r.ID, AlertID: r.AlertID, Status: r.Status})
	}
	return nil
}

// Register adds pipeline workers and periodic jobs to River.
func (s *Service) Register(w *river.Workers) []*river.PeriodicJob {
	river.AddWorker(w, &DeliverWorker{S: s})
	river.AddWorker(w, &ReleaseWorker{S: s})
	river.AddWorker(w, &HealthcheckWorker{S: s})
	river.AddWorker(w, &HealthSweepWorker{S: s})
	river.AddWorker(w, &ExpireSweepWorker{S: s})
	river.AddWorker(w, &NotifyStatusWorker{S: s})
	river.AddWorker(w, &CredentialExpiryWorker{S: s})
	river.AddWorker(w, &HeartbeatWorker{S: s})
	river.AddWorker(w, &RetentionWorker{S: s})
	return []*river.PeriodicJob{
		river.NewPeriodicJob(river.PeriodicInterval(time.Minute), func() (river.JobArgs, *river.InsertOpts) { return jobs.HealthSweep{}, nil }, &river.PeriodicJobOpts{RunOnStart: true}),
		river.NewPeriodicJob(river.PeriodicInterval(5*time.Minute), func() (river.JobArgs, *river.InsertOpts) { return jobs.ExpireSweep{}, nil }, &river.PeriodicJobOpts{RunOnStart: true}),
		river.NewPeriodicJob(river.PeriodicInterval(time.Minute), func() (river.JobArgs, *river.InsertOpts) { return jobs.Heartbeat{}, nil }, &river.PeriodicJobOpts{RunOnStart: true}),
		river.NewPeriodicJob(river.PeriodicInterval(6*time.Hour), func() (river.JobArgs, *river.InsertOpts) { return jobs.CredentialExpiryCheck{}, nil }, &river.PeriodicJobOpts{RunOnStart: true}),
		river.NewPeriodicJob(river.PeriodicInterval(24*time.Hour), func() (river.JobArgs, *river.InsertOpts) { return jobs.RetentionCleanup{}, nil }, &river.PeriodicJobOpts{RunOnStart: true}),
	}
}
