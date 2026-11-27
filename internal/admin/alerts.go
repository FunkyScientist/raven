package admin

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/FunkyScientist/raven/internal/db/gen"
	"github.com/FunkyScientist/raven/internal/jobs"
)

type AlertSummary struct {
	ID            uuid.UUID `json:"id"`
	ProjectID     uuid.UUID `json:"projectId"`
	ProjectSlug   string    `json:"projectSlug"`
	ProjectName   string    `json:"projectName"`
	Level         string    `json:"level" enum:"info,warning,critical"`
	Subject       string    `json:"subject"`
	Message       string    `json:"message"`
	Tags          []string  `json:"tags"`
	IsSystem      bool      `json:"isSystem"`
	IsTest        bool      `json:"isTest"`
	CreatedAt     time.Time `json:"createdAt"`
	DeliveryCount int64     `json:"deliveryCount"`
	SentCount     int64     `json:"sentCount"`
	FailedCount   int64     `json:"failedCount"`
	PendingCount  int64     `json:"pendingCount"`
	RepeatCount   int32     `json:"repeatCount"`
}

type DeliveryOut struct {
	ID                uuid.UUID  `json:"id"`
	DestinationID     *uuid.UUID `json:"destinationId,omitempty"`
	DestinationSlug   string     `json:"destinationSlug"`
	DestinationName   string     `json:"destinationName"`
	ConnectionID      uuid.UUID  `json:"connectionId"`
	ConnectionKind    string     `json:"connectionKind"`
	ConnectionName    string     `json:"connectionName"`
	Status            string     `json:"status" enum:"pending,sending,held,sent,failed,expired,suppressed,cancelled"`
	Attempts          int32      `json:"attempts"`
	LastError         string     `json:"lastError"`
	ProviderMessageID string     `json:"providerMessageId,omitempty"`
	DigestID          *uuid.UUID `json:"digestId,omitempty"`
	IsDigest          bool       `json:"isDigest"`
	HeldSince         *time.Time `json:"heldSince,omitempty"`
	SentAt            *time.Time `json:"sentAt,omitempty"`
	CreatedAt         time.Time  `json:"createdAt"`
	UpdatedAt         time.Time  `json:"updatedAt"`
}

type AttachmentOut struct {
	ID          uuid.UUID `json:"id"`
	Filename    string    `json:"filename"`
	ContentType string    `json:"contentType"`
	Size        int64     `json:"size"`
	Purged      bool      `json:"purged"`
}

type AlertDetail struct {
	AlertSummary
	Format      string          `json:"format"`
	Metadata    map[string]any  `json:"metadata"`
	DedupeKey   string          `json:"dedupeKey,omitempty"`
	ExpiresAt   *time.Time      `json:"expiresAt,omitempty"`
	SourceIP    string          `json:"sourceIp,omitempty"`
	Deliveries  []DeliveryOut   `json:"deliveries"`
	Attachments []AttachmentOut `json:"attachments"`
}

func encodeCursor(t time.Time, id uuid.UUID) string {
	return base64.RawURLEncoding.EncodeToString([]byte(t.UTC().Format(time.RFC3339Nano) + "|" + id.String()))
}

func decodeCursor(c string) (time.Time, uuid.UUID, error) {
	b, err := base64.RawURLEncoding.DecodeString(c)
	if err != nil {
		return time.Time{}, uuid.Nil, err
	}
	ts, ids, ok := strings.Cut(string(b), "|")
	if !ok {
		return time.Time{}, uuid.Nil, errors.New("bad cursor")
	}
	t, err := time.Parse(time.RFC3339Nano, ts)
	if err != nil {
		return t, uuid.Nil, err
	}
	id, err := uuid.Parse(ids)
	return t, id, err
}

func (s *Server) registerAlerts(api huma.API) {
	tags := []string{"alerts"}

	type listIn struct {
		Project string `query:"project" doc:"Project ID or slug"`
		Level   string `query:"level" enum:"info,warning,critical,"`
		Status  string `query:"status" enum:"pending,sending,held,sent,failed,expired,suppressed,cancelled,"`
		Q       string `query:"q" maxLength:"200"`
		Cursor  string `query:"cursor"`
		Limit   int32  `query:"limit" default:"50" minimum:"1" maximum:"200"`
	}
	type listOut struct {
		Body struct {
			Items      []AlertSummary `json:"items"`
			NextCursor string         `json:"nextCursor,omitempty"`
		}
	}
	huma.Register(api, secured(huma.Operation{OperationID: "list-alerts", Method: "GET", Path: "/alerts", Tags: tags}),
		func(ctx context.Context, in *listIn) (*listOut, error) {
			arg := gen.ListAlertsParams{Limit: in.Limit}
			if in.Project != "" {
				p, err := s.project(ctx, in.Project)
				if err != nil {
					return nil, err
				}
				arg.Project = &p.ID
			}
			if in.Level != "" {
				l := gen.AlertLevel(in.Level)
				arg.Level = &l
			}
			if in.Status != "" {
				st := gen.DeliveryStatus(in.Status)
				arg.Status = &st
			}
			// "#a1b2c3" is how alerts show their short ID in messages.
			if q := strings.TrimPrefix(strings.TrimSpace(in.Q), "#"); q != "" {
				arg.Q = &q
			}
			if in.Cursor != "" {
				t, id, err := decodeCursor(in.Cursor)
				if err != nil {
					return nil, huma.Error400BadRequest("invalid cursor")
				}
				arg.BeforeAt, arg.BeforeID = &t, &id
			}
			rows, err := s.q.ListAlerts(ctx, arg)
			if err != nil {
				return nil, err
			}
			out := &listOut{}
			out.Body.Items = make([]AlertSummary, 0, len(rows))
			for _, r := range rows {
				out.Body.Items = append(out.Body.Items, AlertSummary{
					ID: r.ID, ProjectID: r.ProjectID, ProjectSlug: r.ProjectSlug, ProjectName: r.ProjectName, Level: string(r.Level),
					Subject: r.Subject, Message: truncate(r.Message, 300), Tags: r.Tags, IsSystem: r.IsSystem, IsTest: r.IsTest, CreatedAt: r.CreatedAt,
					DeliveryCount: r.DeliveryCount, SentCount: r.SentCount, FailedCount: r.FailedCount, PendingCount: r.PendingCount, RepeatCount: r.RepeatCount,
				})
			}
			if len(rows) == int(in.Limit) {
				last := rows[len(rows)-1]
				out.Body.NextCursor = encodeCursor(last.CreatedAt, last.ID)
			}
			return out, nil
		})

	huma.Register(api, secured(huma.Operation{OperationID: "get-alert", Method: "GET", Path: "/alerts/{id}", Tags: tags}),
		func(ctx context.Context, in *IDPath) (*struct{ Body AlertDetail }, error) {
			a, err := s.q.GetAlert(ctx, in.ID)
			if errors.Is(err, pgx.ErrNoRows) {
				return nil, huma.Error404NotFound("Alert not found")
			} else if err != nil {
				return nil, err
			}
			p, err := s.q.GetProject(ctx, a.ProjectID)
			if err != nil {
				return nil, err
			}
			out := AlertDetail{AlertSummary: AlertSummary{
				ID: a.ID, ProjectID: p.ID, ProjectSlug: p.Slug, ProjectName: p.Name, Level: string(a.Level), Subject: a.Subject,
				Message: a.Message, Tags: a.Tags, IsSystem: a.IsSystem, IsTest: a.IsTest, CreatedAt: a.CreatedAt, RepeatCount: 1,
			}, Format: string(a.Format), ExpiresAt: a.ExpiresAt, Metadata: map[string]any{}}
			_ = json.Unmarshal(a.Metadata, &out.Metadata)
			if a.DedupeKey != nil {
				out.DedupeKey = *a.DedupeKey
				var n int32
				if err := s.Pool.QueryRow(ctx, `SELECT count FROM dedupe_state WHERE alert_id = $1`, a.ID).Scan(&n); err == nil {
					out.RepeatCount = n
				}
			}
			if a.SourceIp != nil {
				out.SourceIP = a.SourceIp.String()
			}
			dls, err := s.q.ListAlertDeliveries(ctx, a.ID)
			if err != nil {
				return nil, err
			}
			out.Deliveries = make([]DeliveryOut, 0, len(dls))
			for _, d := range dls {
				do := DeliveryOut{ID: d.ID, DestinationID: d.DestinationID, DestinationSlug: d.DestinationSlug, DestinationName: d.DestinationName,
					ConnectionID: d.ConnectionID, ConnectionKind: string(d.ConnectionKind), ConnectionName: d.ConnectionName, Status: string(d.Status),
					Attempts: d.Attempts, LastError: d.LastError, DigestID: d.DigestID, IsDigest: d.DigestBody != nil, HeldSince: d.HeldSince,
					SentAt: d.SentAt, CreatedAt: d.CreatedAt, UpdatedAt: d.UpdatedAt}
				if d.ProviderMessageID != nil {
					do.ProviderMessageID = *d.ProviderMessageID
				}
				out.Deliveries = append(out.Deliveries, do)
				switch d.Status {
				case gen.DeliveryStatusSent:
					out.SentCount++
				case gen.DeliveryStatusFailed, gen.DeliveryStatusExpired:
					out.FailedCount++
				case gen.DeliveryStatusPending, gen.DeliveryStatusSending, gen.DeliveryStatusHeld:
					out.PendingCount++
				}
			}
			out.DeliveryCount = int64(len(dls))
			atts, err := s.q.ListAttachments(ctx, a.ID)
			if err != nil {
				return nil, err
			}
			out.Attachments = make([]AttachmentOut, 0, len(atts))
			for _, at := range atts {
				out.Attachments = append(out.Attachments, AttachmentOut{at.ID, at.Filename, at.ContentType, at.SizeBytes, at.PurgedAt != nil})
			}
			return &struct{ Body AlertDetail }{out}, nil
		})

	type delRef struct {
		ID uuid.UUID `path:"id"`
	}
	huma.Register(api, secured(huma.Operation{OperationID: "retry-delivery", Method: "POST", Path: "/deliveries/{id}/retry", Tags: tags}),
		func(ctx context.Context, in *delRef) (*Empty, error) {
			d, err := s.q.GetDelivery(ctx, in.ID)
			if err != nil {
				return nil, huma.Error404NotFound("Delivery not found")
			}
			switch d.Status {
			case gen.DeliveryStatusFailed, gen.DeliveryStatusExpired, gen.DeliveryStatusCancelled, gen.DeliveryStatusHeld:
			default:
				return nil, huma.Error409Conflict(fmt.Sprintf("Can't retry a delivery that is %s", d.Status))
			}
			err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
				row, err := s.q.WithTx(tx).SetDeliveryStatus(ctx, gen.SetDeliveryStatusParams{ID: d.ID, Status: gen.DeliveryStatusPending, LastError: ""})
				if err != nil {
					return err
				}
				// a manual retry ignores the alert's expiry
				if _, err := tx.Exec(ctx, `UPDATE alerts SET expires_at = NULL WHERE id = $1 AND expires_at < now()`, row.AlertID); err != nil {
					return err
				}
				_, err = s.Svc.River.InsertTx(ctx, tx, jobs.Deliver{DeliveryID: d.ID}, nil)
				return err
			})
			if err != nil {
				return nil, err
			}
			s.Bus.Publish("delivery.updated", map[string]any{"id": d.ID, "alertId": d.AlertID, "status": "pending"})
			s.audit(ctx, "delivery.retry", "delivery", d.ID.String(), nil)
			return &Empty{}, nil
		})

	huma.Register(api, secured(huma.Operation{OperationID: "cancel-delivery", Method: "POST", Path: "/deliveries/{id}/cancel", Tags: tags}),
		func(ctx context.Context, in *delRef) (*Empty, error) {
			d, err := s.q.GetDelivery(ctx, in.ID)
			if err != nil {
				return nil, huma.Error404NotFound("Delivery not found")
			}
			if d.Status != gen.DeliveryStatusPending && d.Status != gen.DeliveryStatusHeld {
				return nil, huma.Error409Conflict(fmt.Sprintf("Can't cancel a delivery that is %s", d.Status))
			}
			if _, err := s.q.SetDeliveryStatus(ctx, gen.SetDeliveryStatusParams{ID: d.ID, Status: gen.DeliveryStatusCancelled, LastError: "cancelled from the dashboard"}); err != nil {
				return nil, err
			}
			s.Bus.Publish("delivery.updated", map[string]any{"id": d.ID, "alertId": d.AlertID, "status": "cancelled"})
			s.audit(ctx, "delivery.cancel", "delivery", d.ID.String(), nil)
			return &Empty{}, nil
		})
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}
