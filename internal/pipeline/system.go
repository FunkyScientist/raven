package pipeline

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"

	"github.com/FunkyScientist/raven/internal/core"
	"github.com/FunkyScientist/raven/internal/db/gen"
	"github.com/FunkyScientist/raven/internal/health"
	"github.com/FunkyScientist/raven/internal/jobs"
)

// A plain disconnect has to last this long before anyone is told
// (whatsmeow and SMTP servers often recover by themselves).
const disconnectGrace = 60 * time.Second

// --- settings ------------------------------------------------------------------

type Settings struct {
	AttachmentRetentionDays int    `json:"attachmentRetentionDays"`
	HeartbeatURL            string `json:"heartbeatUrl"`
}

func (s *Service) Settings(ctx context.Context) Settings {
	out := Settings{AttachmentRetentionDays: 7}
	if v, err := s.Q.GetSetting(ctx, "attachment_retention_days"); err == nil {
		_ = json.Unmarshal(v, &out.AttachmentRetentionDays)
	}
	if v, err := s.Q.GetSetting(ctx, "heartbeat_url"); err == nil {
		_ = json.Unmarshal(v, &out.HeartbeatURL)
	}
	return out
}

func (s *Service) SaveSettings(ctx context.Context, st Settings) error {
	days, _ := json.Marshal(st.AttachmentRetentionDays)
	url, _ := json.Marshal(st.HeartbeatURL)
	if err := s.Q.SetSetting(ctx, gen.SetSettingParams{Key: "attachment_retention_days", Value: days}); err != nil {
		return err
	}
	return s.Q.SetSetting(ctx, gen.SetSettingParams{Key: "heartbeat_url", Value: url})
}

// AccentColor is the dashboard and docs accent as #rrggbb, or "" for the default.
func (s *Service) AccentColor(ctx context.Context) string {
	var c string
	if v, err := s.Q.GetSetting(ctx, "accent_color"); err == nil {
		_ = json.Unmarshal(v, &c)
	}
	return c
}

func (s *Service) SetAccentColor(ctx context.Context, c string) error {
	v, _ := json.Marshal(c)
	return s.Q.SetSetting(ctx, gen.SetSettingParams{Key: "accent_color", Value: v})
}

// --- system alerts ---------------------------------------------------------------

type SystemAlert struct {
	Level     core.Level
	Subject   string
	Message   string
	DedupeKey string
	Exclude   []uuid.UUID // connections that must not carry this alert
	Metadata  map[string]any
}

var ErrNoSystemDestinations = errors.New("no system destinations configured")

// RaiseSystemAlert sends an alert about Raven itself to the system destinations.
func (s *Service) RaiseSystemAlert(ctx context.Context, a SystemAlert) (*IngestResult, error) {
	p, err := s.Q.GetSystemProject(ctx)
	if err != nil {
		return nil, err
	}
	ids, err := s.Q.ListEnabledDestinationIDs(ctx, p.ID)
	if err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		s.Log.Warn("system alert dropped: no system destinations", "subject", a.Subject)
		return nil, ErrNoSystemDestinations
	}
	res, err := s.Ingest(ctx, IngestInput{
		Project: p, Level: string(a.Level), Subject: a.Subject, Message: a.Message, Format: "markdown",
		DedupeKey: a.DedupeKey, Metadata: a.Metadata, IsSystem: true, DestinationIDs: ids, ExcludeConnections: a.Exclude,
	})
	var ie *IngestError
	if errors.As(err, &ie) && ie.Code == "no_destinations" {
		s.Log.Warn("system alert dropped: every system destination uses the affected connection", "subject", a.Subject)
		return nil, ErrNoSystemDestinations
	}
	return res, err
}

// notifyStatus reacts to connection status transitions (called from SetStatus).
func (s *Service) notifyStatus(ctx context.Context, prev, now gen.Connection) {
	if !now.NotifyOnStatus {
		return
	}
	to := health.Status(now.Status)
	from := health.Status(prev.Status)
	switch {
	case to == health.NeedsAction || to == health.Disconnected:
		opts := &river.InsertOpts{}
		if to == health.Disconnected {
			opts.ScheduledAt = time.Now().Add(disconnectGrace)
		}
		if _, err := s.River.Insert(ctx, jobs.NotifyStatus{ConnectionID: now.ID, Status: string(to)}, opts); err != nil {
			s.Log.Warn("enqueue notify_status", "err", err)
		}
	case (to == health.Healthy || to == health.Degraded) && from.IsDown() && now.DownNotifiedAt != nil:
		held, _ := s.Q.CountHeld(ctx, now.ID)
		msg := "Back to normal."
		if held > 0 {
			msg = fmt.Sprintf("Back to normal. Releasing **%d** held alert%s.", held, plural(held))
		}
		down := time.Since(*now.DownNotifiedAt).Round(time.Minute)
		_, _ = s.RaiseSystemAlert(ctx, SystemAlert{
			Level: core.Info, Subject: fmt.Sprintf("✅ %s is back", now.Name), Message: msg,
			DedupeKey: fmt.Sprintf("conn:%s:recovered:%d", now.ID, now.DownNotifiedAt.Unix()),
			Metadata:  map[string]any{"connection": now.Name, "kind": string(now.Kind), "down for": down.String()},
		})
		_ = s.Q.SetDownNotified(ctx, gen.SetDownNotifiedParams{ID: now.ID, DownNotifiedAt: nil})
	}
}

func plural(n int64) string {
	if n == 1 {
		return ""
	}
	return "s"
}

type NotifyStatusWorker struct {
	river.WorkerDefaults[jobs.NotifyStatus]
	S *Service
}

func (w *NotifyStatusWorker) Work(ctx context.Context, job *river.Job[jobs.NotifyStatus]) error {
	s := w.S
	c, err := s.Q.GetConnection(ctx, job.Args.ConnectionID)
	if err != nil {
		return nil
	}
	if string(c.Status) != job.Args.Status || !c.NotifyOnStatus || !c.Enabled {
		return nil // recovered (or changed) during the grace period
	}
	level, subject := core.Critical, fmt.Sprintf("🔴 %s needs attention", c.Name)
	what := "Raven can't send through this connection until you fix it."
	if c.Status == gen.ConnectionStatusDisconnected {
		level, subject = core.Warning, fmt.Sprintf("🟠 %s is disconnected", c.Name)
		what = "Raven keeps retrying and will send held alerts once it's back."
	}
	held, _ := s.Q.CountHeld(ctx, c.ID)
	msg := fmt.Sprintf("**%s**\n\n%s", c.StatusReason, what)
	if held > 0 {
		msg += fmt.Sprintf("\n\n%d alert%s held so far.", held, plural(held))
	}
	_, err = s.RaiseSystemAlert(ctx, SystemAlert{
		Level: level, Subject: subject, Message: msg,
		DedupeKey: fmt.Sprintf("conn:%s:%s", c.ID, c.Status),
		Exclude:   []uuid.UUID{c.ID},
		Metadata:  map[string]any{"connection": c.Name, "kind": string(c.Kind), "status": string(c.Status)},
	})
	if err != nil && !errors.Is(err, ErrNoSystemDestinations) {
		return err
	}
	now := time.Now()
	return s.Q.SetDownNotified(ctx, gen.SetDownNotifiedParams{ID: c.ID, DownNotifiedAt: &now})
}

// --- credential expiry -------------------------------------------------------------

type CredentialExpiryWorker struct {
	river.WorkerDefaults[jobs.CredentialExpiryCheck]
	S *Service
}

func (w *CredentialExpiryWorker) Work(ctx context.Context, _ *river.Job[jobs.CredentialExpiryCheck]) error {
	s := w.S
	conns, err := s.Q.ListExpiringCredentials(ctx)
	if err != nil {
		return err
	}
	for _, c := range conns {
		days := int(math.Ceil(time.Until(*c.CredentialExpiresAt).Hours() / 24))
		threshold := 0
		for _, t := range []int{14, 7, 1} {
			if days <= t {
				threshold = t
			}
		}
		if days <= 0 {
			threshold = 0
		} else if threshold == 0 {
			continue
		}
		key := fmt.Sprintf("cred:%s:%d:%s", c.ID, threshold, c.CredentialExpiresAt.Format("2006-01-02"))
		if seen, _ := s.Q.SystemAlertExists(ctx, &key); seen {
			continue
		}
		level, subject := core.Warning, fmt.Sprintf("🔑 %s credentials expire in %d day%s", c.Name, days, plural(int64(days)))
		if days <= 1 {
			level = core.Critical
		}
		if days <= 0 {
			subject = fmt.Sprintf("🔑 %s credentials have expired", c.Name)
		}
		_, err := s.RaiseSystemAlert(ctx, SystemAlert{
			Level: level, Subject: subject, DedupeKey: key,
			Message:  fmt.Sprintf("The secret expires on **%s**. Create a new one and replace it on the connection page.", c.CredentialExpiresAt.Format("Jan 2, 2006")),
			Metadata: map[string]any{"connection": c.Name, "kind": string(c.Kind)},
		})
		if err != nil && !errors.Is(err, ErrNoSystemDestinations) {
			s.Log.Warn("credential expiry alert", "err", err)
		}
	}
	return nil
}

// --- heartbeat ------------------------------------------------------------------------

type HeartbeatWorker struct {
	river.WorkerDefaults[jobs.Heartbeat]
	S *Service
}

var heartbeatClient = &http.Client{Timeout: 10 * time.Second}

func (w *HeartbeatWorker) Work(ctx context.Context, _ *river.Job[jobs.Heartbeat]) error {
	url := w.S.Settings(ctx).HeartbeatURL
	if url == "" {
		return nil
	}
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil
	}
	req.Header.Set("User-Agent", "raven-heartbeat")
	res, err := heartbeatClient.Do(req)
	if err != nil {
		w.S.Log.Warn("heartbeat failed", "err", err)
		return nil
	}
	res.Body.Close()
	if res.StatusCode >= 300 {
		w.S.Log.Warn("heartbeat returned an error", "status", res.StatusCode)
	}
	return nil
}

// --- retention ----------------------------------------------------------------------------

type RetentionWorker struct {
	river.WorkerDefaults[jobs.RetentionCleanup]
	S *Service
}

func (w *RetentionWorker) Work(ctx context.Context, _ *river.Job[jobs.RetentionCleanup]) error {
	s := w.S
	n, err := s.Q.DeleteOldAlerts(ctx)
	if err != nil {
		return err
	}
	days := s.Settings(ctx).AttachmentRetentionDays
	if days < 1 {
		days = 7
	}
	purged := 0
	for {
		rows, err := s.Q.ListPurgeableAttachments(ctx, int32(days))
		if err != nil || len(rows) == 0 {
			break
		}
		for _, r := range rows {
			if err := s.Q.MarkAttachmentPurged(ctx, r.ID); err != nil {
				return err
			}
			if used, _ := s.Q.StoragePathInUse(ctx, r.StoragePath); !used {
				_ = s.Store.Remove(r.StoragePath)
			}
			purged++
		}
	}
	// files whose alerts were deleted outright
	paths, err := s.Q.ListAllStoragePaths(ctx)
	if err == nil {
		removed, _ := s.Store.Prune(paths)
		purged += removed
	}
	if n > 0 || purged > 0 {
		s.Log.Info("retention cleanup", "alerts_deleted", n, "files_purged", purged)
	}
	return nil
}
