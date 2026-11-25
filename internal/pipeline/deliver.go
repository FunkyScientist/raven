package pipeline

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"github.com/FunkyScientist/raven/internal/core"
	"github.com/FunkyScientist/raven/internal/db/gen"
	"github.com/FunkyScientist/raven/internal/health"
	"github.com/FunkyScientist/raven/internal/jobs"
	"github.com/FunkyScientist/raven/internal/providers"
)

type DeliverWorker struct {
	river.WorkerDefaults[jobs.Deliver]
	S *Service
}

func (w *DeliverWorker) Timeout(*river.Job[jobs.Deliver]) time.Duration { return 3 * time.Minute }

func (w *DeliverWorker) Work(ctx context.Context, job *river.Job[jobs.Deliver]) error {
	s := w.S
	d, err := s.Q.GetDelivery(ctx, job.Args.DeliveryID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	} else if err != nil {
		return err
	}
	if d.Status != gen.DeliveryStatusPending && d.Status != gen.DeliveryStatusSending {
		return nil // cancelled, already sent, held …
	}
	a, err := s.Q.GetAlert(ctx, d.AlertID)
	if err != nil {
		return err
	}
	p, err := s.Q.GetProject(ctx, a.ProjectID)
	if err != nil {
		return err
	}
	if a.ExpiresAt != nil && a.ExpiresAt.Before(time.Now()) {
		return s.finish(ctx, d, gen.DeliveryStatusExpired, "alert expired before it could be sent")
	}
	connRow, err := s.Q.GetConnection(ctx, d.ConnectionID)
	if err != nil {
		return err
	}
	if !connRow.Enabled {
		return s.finish(ctx, d, gen.DeliveryStatusFailed, "connection is turned off")
	}
	if health.Status(connRow.Status).IsDown() {
		return s.holdOrFail(ctx, d, p, "connection "+string(connRow.Status))
	}
	if d.DestinationID == nil {
		return s.finish(ctx, d, gen.DeliveryStatusFailed, "destination was deleted")
	}
	destRow, err := s.Q.GetDestination(ctx, *d.DestinationID)
	if errors.Is(err, pgx.ErrNoRows) {
		return s.finish(ctx, d, gen.DeliveryStatusFailed, "destination was deleted")
	} else if err != nil {
		return err
	}

	prov, err := s.Providers.Get(core.Kind(connRow.Kind))
	if err != nil {
		return s.finish(ctx, d, gen.DeliveryStatusFailed, err.Error())
	}
	conn, err := s.Connection(ctx, connRow)
	if err != nil {
		_, _ = s.SetStatus(ctx, connRow.ID, health.NeedsAction, "can't decrypt credentials; re-enter the secret", int(connRow.ConsecutiveFailures))
		return s.holdOrFail(ctx, d, p, err.Error())
	}
	msg, err := s.message(ctx, a, p, d)
	if err != nil {
		return err
	}

	if err := s.waitConn(ctx, conn.ID, conn.Kind); err != nil {
		return err
	}
	if err := s.Q.MarkSending(ctx, d.ID); err != nil {
		return err
	}
	d.Status = gen.DeliveryStatusSending
	s.publishDelivery(d)

	start := time.Now()
	sctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	res, sendErr := prov.Send(sctx, conn, &core.Destination{ID: destRow.ID, Slug: destRow.Slug, Name: destRow.Name, Target: destRow.Target}, msg)
	cancel()
	observeSend(conn.Kind, time.Since(start))

	if sendErr == nil {
		var pid *string
		if res.ProviderMessageID != "" {
			pid = &res.ProviderMessageID
		}
		if err := s.Q.MarkSent(ctx, gen.MarkSentParams{ID: d.ID, ProviderMessageID: pid}); err != nil {
			return err
		}
		d.Status, d.LastError = gen.DeliveryStatusSent, ""
		s.publishDelivery(d)
		countDelivery(conn.Kind, "sent")
		// a successful send proves the connection works
		if connRow.Status != gen.ConnectionStatusHealthy && connRow.Status != gen.ConnectionStatusDegraded {
			_, _ = s.SetStatus(ctx, conn.ID, health.Healthy, "", 0)
		}
		return nil
	}

	cls, after := providers.Classify(sendErr)
	msgErr := sendErr.Error()
	s.Log.Warn("delivery failed", "delivery_id", d.ID, "connection_id", conn.ID, "class", cls.String(), "attempt", job.Attempt, "err", msgErr)
	switch cls {
	case providers.ErrPermanent:
		countDelivery(conn.Kind, "failed")
		return s.finish(ctx, d, gen.DeliveryStatusFailed, msgErr)
	case providers.ErrAuth:
		_, _ = s.SetStatus(ctx, conn.ID, health.NeedsAction, msgErr, int(connRow.ConsecutiveFailures)+1)
		return s.holdOrFail(ctx, d, p, msgErr)
	case providers.ErrConnectionDown:
		_, _ = s.SetStatus(ctx, conn.ID, health.Disconnected, msgErr, int(connRow.ConsecutiveFailures)+1)
		return s.holdOrFail(ctx, d, p, msgErr)
	case providers.ErrRateLimited:
		_, _ = s.Q.SetDeliveryStatus(ctx, gen.SetDeliveryStatusParams{ID: d.ID, Status: gen.DeliveryStatusPending, LastError: msgErr})
		if after <= 0 {
			after = 5 * time.Second
		}
		return river.JobSnooze(after)
	default:
		if job.Attempt >= job.MaxAttempts {
			countDelivery(conn.Kind, "failed")
			return s.finish(ctx, d, gen.DeliveryStatusFailed, fmt.Sprintf("gave up after %d attempts: %s", job.Attempt, msgErr))
		}
		row, _ := s.Q.SetDeliveryStatus(ctx, gen.SetDeliveryStatusParams{ID: d.ID, Status: gen.DeliveryStatusPending, LastError: msgErr})
		s.publishDelivery(row)
		return sendErr // River retries with backoff
	}
}

func (s *Service) finish(ctx context.Context, d gen.Delivery, st gen.DeliveryStatus, reason string) error {
	row, err := s.Q.SetDeliveryStatus(ctx, gen.SetDeliveryStatusParams{ID: d.ID, Status: st, LastError: reason})
	if err != nil {
		return err
	}
	s.publishDelivery(row)
	return nil
}

func (s *Service) holdOrFail(ctx context.Context, d gen.Delivery, p gen.Project, reason string) error {
	if p.QueueWhenDisconnected {
		countDelivery("", "held")
		return s.finish(ctx, d, gen.DeliveryStatusHeld, reason)
	}
	return s.finish(ctx, d, gen.DeliveryStatusFailed, reason)
}

// message builds the provider-facing message for a delivery.
func (s *Service) message(ctx context.Context, a gen.Alert, p gen.Project, d gen.Delivery) (*core.Message, error) {
	m := &core.Message{
		AlertID: a.ID, Project: p.Slug, ProjectName: p.Name, Level: core.Level(a.Level), Subject: a.Subject,
		Body: a.Message, Format: core.Format(a.Format), Tags: a.Tags, CreatedAt: a.CreatedAt, IsTest: a.IsTest,
	}
	_ = json.Unmarshal(a.Metadata, &m.Metadata)
	if d.DigestBody != nil {
		var dg digest
		if err := json.Unmarshal([]byte(*d.DigestBody), &dg); err == nil {
			m.Subject, m.Body, m.Level, m.Format, m.IsDigest = dg.Subject, dg.Body, core.Level(dg.Level), core.Markdown, true
			m.Metadata, m.Tags = nil, nil
			m.CreatedAt = d.CreatedAt
			return m, nil
		}
	}
	atts, err := s.Q.ListAttachments(ctx, a.ID)
	if err != nil {
		return nil, err
	}
	for _, at := range atts {
		path := ""
		if at.PurgedAt == nil {
			path = s.Store.Abs(at.StoragePath)
		}
		m.Attachments = append(m.Attachments, core.Attachment{Filename: at.Filename, ContentType: at.ContentType, Size: at.SizeBytes, Path: path})
	}
	return m, nil
}
