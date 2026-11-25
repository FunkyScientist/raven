package pipeline

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/netip"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/riverqueue/river"

	"github.com/FunkyScientist/raven/internal/attachments"
	"github.com/FunkyScientist/raven/internal/core"
	"github.com/FunkyScientist/raven/internal/core/resolver"
	"github.com/FunkyScientist/raven/internal/db/gen"
	"github.com/FunkyScientist/raven/internal/health"
	"github.com/FunkyScientist/raven/internal/jobs"
)

type File struct {
	Filename    string
	ContentType string
	Reader      io.Reader
}

type IngestInput struct {
	Project        gen.Project
	APIKeyID       *uuid.UUID
	Level          string
	Subject        string
	Message        string
	Format         string
	Tags           []string
	Channels       []string
	Destinations   []string
	Metadata       map[string]any
	DedupeKey      string
	IdempotencyKey string
	ExpiresIn      time.Duration
	SourceIP       netip.Addr
	Files          []File
	IsSystem       bool
	IsTest         bool
	// ExcludeConnections drops destinations on these connections (system alerts).
	ExcludeConnections []uuid.UUID
	// DestinationIDs selects destinations by ID (system alerts, tests).
	DestinationIDs []uuid.UUID
}

type DeliveryInfo struct {
	ID          uuid.UUID `json:"id"`
	Destination string    `json:"destination"`
	Channel     string    `json:"channel"`
	Status      string    `json:"status"`
	Note        string    `json:"note,omitempty"`
}

type IngestResult struct {
	AlertID      uuid.UUID      `json:"alertId"`
	Deduplicated bool           `json:"deduplicated"`
	Count        int32          `json:"count,omitempty"`
	Deliveries   []DeliveryInfo `json:"deliveries,omitempty"`
	Existing     bool           `json:"-"`
}

// IngestError carries an HTTP status for the API layer.
type IngestError struct {
	Status     int
	Code       string
	Message    string
	Extra      map[string]any
	RetryAfter time.Duration
}

func (e *IngestError) Error() string { return e.Message }

func bad(status int, code, msg string) *IngestError {
	return &IngestError{Status: status, Code: code, Message: msg}
}

var validChannels = []string{"email", "smtp", "graph", "discord", "whatsapp"}

func (in *IngestInput) normalize(p gen.Project) error {
	in.Message = strings.TrimSpace(in.Message)
	in.Subject = strings.TrimSpace(in.Subject)
	if in.Message == "" {
		return bad(400, "invalid_message", "message is required")
	}
	if len(in.Message) > 64<<10 {
		return bad(400, "invalid_message", "message is longer than 64 KB")
	}
	if len(in.Subject) > 300 {
		return bad(400, "invalid_subject", "subject is longer than 300 characters")
	}
	if in.Level == "" {
		in.Level = "info"
	}
	if !core.Level(in.Level).Valid() {
		return bad(400, "invalid_level", "level must be info, warning or critical")
	}
	if in.Format == "" {
		in.Format = string(p.DefaultFormat)
	}
	if in.Format != "text" && in.Format != "markdown" && in.Format != "html" {
		return bad(400, "invalid_format", "format must be text, markdown or html")
	}
	for _, c := range in.Channels {
		if !slices.Contains(validChannels, c) {
			return bad(400, "invalid_channel", fmt.Sprintf("unknown channel %q", c))
		}
	}
	if len(in.Tags) > 20 {
		return bad(400, "invalid_tags", "at most 20 tags")
	}
	for i, t := range in.Tags {
		in.Tags[i] = strings.TrimSpace(t)
	}
	if in.Metadata == nil {
		in.Metadata = map[string]any{}
	}
	if len(in.Files) > maxFiles {
		return bad(413, "too_many_files", fmt.Sprintf("at most %d attachments", maxFiles))
	}
	return nil
}

const maxFiles = 10

// Ingest validates, dedupes, stores and enqueues an alert.
func (s *Service) Ingest(ctx context.Context, in IngestInput) (*IngestResult, error) {
	p := in.Project
	if err := in.normalize(p); err != nil {
		return nil, err
	}
	if !p.Enabled {
		return nil, bad(403, "project_disabled", "project is disabled")
	}
	if !in.IsSystem && !in.IsTest {
		if ok, wait := s.allowProject(p); !ok {
			e := bad(429, "rate_limited", "project rate limit exceeded")
			e.RetryAfter = wait
			return nil, e
		}
	}

	// idempotency
	if in.IdempotencyKey != "" {
		a, err := s.Q.GetAlertByIdempotency(ctx, gen.GetAlertByIdempotencyParams{ProjectID: p.ID, IdempotencyKey: &in.IdempotencyKey})
		if err == nil {
			res, err := s.resultFor(ctx, a.ID)
			if err != nil {
				return nil, err
			}
			res.Existing = true
			return res, nil
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
	}

	// dedupe (outside the main tx: a cheap check, then re-checked when inserting)
	if in.DedupeKey != "" && p.DedupeWindowSeconds > 0 {
		if res, err := s.checkDedupe(ctx, p, in.DedupeKey); err != nil || res != nil {
			return res, err
		}
	}

	// resolve destinations
	dests, err := s.Q.ListDestinations(ctx, p.ID)
	if err != nil {
		return nil, err
	}
	rules, err := s.Q.ListRules(ctx, p.ID)
	if err != nil {
		return nil, err
	}
	chosen, err := s.resolve(in, dests, rules)
	if err != nil {
		return nil, err
	}

	// attachments go to disk before the transaction
	files, err := s.saveFiles(in.Files)
	if err != nil {
		return nil, err
	}

	alertID := uuid.Must(uuid.NewV7())
	var expires *time.Time
	if in.ExpiresIn > 0 {
		t := time.Now().Add(in.ExpiresIn)
		expires = &t
	} else if p.MaxAlertAgeSeconds != nil && *p.MaxAlertAgeSeconds > 0 {
		t := time.Now().Add(time.Duration(*p.MaxAlertAgeSeconds) * time.Second)
		expires = &t
	}
	meta, _ := json.Marshal(in.Metadata)
	var ip *netip.Addr
	if in.SourceIP.IsValid() {
		ip = &in.SourceIP
	}
	var dk, ik *string
	if in.DedupeKey != "" {
		dk = &in.DedupeKey
	}
	if in.IdempotencyKey != "" {
		ik = &in.IdempotencyKey
	}

	res := &IngestResult{AlertID: alertID}
	var deliveries []gen.Delivery
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := s.Q.WithTx(tx)
		a, err := q.InsertAlert(ctx, gen.InsertAlertParams{
			ID: alertID, ProjectID: p.ID, ApiKeyID: in.APIKeyID, Level: gen.AlertLevel(in.Level),
			Subject: in.Subject, Message: in.Message, Format: gen.MessageFormat(in.Format), Tags: nonNil(in.Tags),
			Metadata: meta, DedupeKey: dk, IdempotencyKey: ik, ExpiresAt: expires, SourceIp: ip,
			IsSystem: in.IsSystem, IsTest: in.IsTest,
		})
		if err != nil {
			return err
		}
		for _, f := range files {
			if err := q.InsertAttachment(ctx, gen.InsertAttachmentParams{
				ID: uuid.Must(uuid.NewV7()), AlertID: a.ID, Filename: f.name, ContentType: f.ctype,
				SizeBytes: f.saved.Size, Sha256: f.saved.SHA256, StoragePath: f.saved.Path,
			}); err != nil {
				return err
			}
		}
		if dk != nil && p.DedupeWindowSeconds > 0 {
			if err := q.UpsertDedupe(ctx, gen.UpsertDedupeParams{ProjectID: p.ID, DedupeKey: *dk, AlertID: a.ID}); err != nil {
				return err
			}
		}
		var inserts []river.InsertManyParams
		for _, d := range chosen {
			status := gen.DeliveryStatusPending
			var held *time.Time
			note := ""
			if health.Status(d.ConnectionStatus).IsDown() && p.QueueWhenDisconnected {
				status = gen.DeliveryStatusHeld
				now := time.Now()
				held = &now
				note = fmt.Sprintf("connection %s; will send on reconnect", strings.ReplaceAll(string(d.ConnectionStatus), "_", " "))
			}
			dl, err := q.InsertDelivery(ctx, gen.InsertDeliveryParams{
				ID: uuid.Must(uuid.NewV7()), AlertID: a.ID, DestinationID: &d.ID, ConnectionID: d.ConnectionID, Status: status, HeldSince: held,
			})
			if err != nil {
				return err
			}
			deliveries = append(deliveries, dl)
			res.Deliveries = append(res.Deliveries, DeliveryInfo{ID: dl.ID, Destination: d.Slug, Channel: core.Kind(d.ConnectionKind).Channel(), Status: string(status), Note: note})
			if status == gen.DeliveryStatusPending {
				inserts = append(inserts, river.InsertManyParams{Args: jobs.Deliver{DeliveryID: dl.ID}})
			}
		}
		if len(inserts) > 0 {
			if _, err := s.River.InsertManyTx(ctx, tx, inserts); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		if isUnique(err) && ik != nil {
			// raced with a duplicate idempotent request
			r, rerr := s.resultFor(ctx, s.alertIDByIdem(ctx, p.ID, *ik))
			if rerr == nil {
				r.Existing = true
				return r, nil
			}
		}
		return nil, err
	}

	s.Bus.Publish("alert.created", map[string]any{"id": alertID, "projectId": p.ID, "level": in.Level, "subject": in.Subject})
	for _, d := range deliveries {
		s.publishDelivery(d)
	}
	return res, nil
}

func (s *Service) resolve(in IngestInput, dests []gen.ListDestinationsRow, rules []gen.ListRulesRow) ([]gen.ListDestinationsRow, error) {
	byID := map[uuid.UUID]gen.ListDestinationsRow{}
	rd := make([]resolver.Destination, 0, len(dests))
	for _, d := range dests {
		if slices.Contains(in.ExcludeConnections, d.ConnectionID) {
			continue
		}
		byID[d.ID] = d
		rd = append(rd, resolver.Destination{
			ID: d.ID, Slug: d.Slug, Kind: core.Kind(d.ConnectionKind), IsDefault: d.IsDefault,
			MinLevel: core.Level(d.MinLevel), Enabled: d.Enabled, ConnectionDisabled: !d.ConnectionEnabled,
		})
	}
	req := resolver.Request{Level: core.Level(in.Level), Tags: in.Tags, Channels: in.Channels, Destinations: in.Destinations}
	if len(in.DestinationIDs) > 0 {
		req.Destinations = nil
		for _, id := range in.DestinationIDs {
			if d, ok := byID[id]; ok {
				req.Destinations = append(req.Destinations, d.Slug)
			}
		}
		if len(req.Destinations) == 0 {
			return nil, bad(422, "no_destinations", "none of the selected destinations are available")
		}
	}
	var rr []resolver.Rule
	for _, r := range rules {
		levels := make([]core.Level, len(r.MatchLevels))
		for i, l := range r.MatchLevels {
			levels[i] = core.Level(l)
		}
		rr = append(rr, resolver.Rule{Priority: int(r.Priority), MatchLevels: levels, MatchTags: r.MatchTags, Stop: r.Stop, Enabled: r.Enabled, Destinations: r.DestinationIds})
	}
	out := resolver.Resolve(req, rd, rr)
	if len(out.UnknownSlugs) > 0 {
		e := bad(422, "unknown_destination", "unknown or disabled destination: "+strings.Join(out.UnknownSlugs, ", "))
		e.Extra = map[string]any{"destinations": out.UnknownSlugs}
		return nil, e
	}
	if len(out.Destinations) == 0 {
		return nil, bad(422, "no_destinations", "no destinations matched; add a default destination to this project")
	}
	chosen := make([]gen.ListDestinationsRow, 0, len(out.Destinations))
	for _, d := range out.Destinations {
		chosen = append(chosen, byID[d.ID])
	}
	return chosen, nil
}

func (s *Service) checkDedupe(ctx context.Context, p gen.Project, key string) (*IngestResult, error) {
	var res *IngestResult
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		q := s.Q.WithTx(tx)
		st, err := q.GetDedupe(ctx, gen.GetDedupeParams{ProjectID: p.ID, DedupeKey: key})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		} else if err != nil {
			return err
		}
		if time.Since(st.FirstSeen) > time.Duration(p.DedupeWindowSeconds)*time.Second {
			return nil
		}
		n, err := q.BumpDedupe(ctx, gen.BumpDedupeParams{ProjectID: p.ID, DedupeKey: key})
		if err != nil {
			return err
		}
		res = &IngestResult{AlertID: st.AlertID, Deduplicated: true, Count: n}
		return nil
	})
	if res != nil {
		s.Bus.Publish("alert.deduplicated", map[string]any{"id": res.AlertID, "count": res.Count})
	}
	return res, err
}

type savedFile struct {
	name, ctype string
	saved       attachments.Saved
}

func (s *Service) saveFiles(files []File) ([]savedFile, error) {
	var out []savedFile
	var total int64
	for _, f := range files {
		name := filepath.Base(strings.ReplaceAll(f.Filename, "\\", "/"))
		if name == "" || name == "." || name == "/" {
			name = "attachment"
		}
		limit := s.Limits.MaxAttachmentBytes
		if rem := s.Limits.MaxAlertBytes - total; rem < limit {
			limit = rem
		}
		var buf bytes.Buffer
		head := io.TeeReader(io.LimitReader(f.Reader, 512), &buf)
		sniff, _ := io.ReadAll(head)
		saved, err := s.Store.Save(io.MultiReader(bytes.NewReader(buf.Bytes()), f.Reader), limit)
		if errors.Is(err, attachments.ErrTooLarge) {
			return nil, bad(413, "attachment_too_large", fmt.Sprintf("%s is over the size limit", name))
		} else if err != nil {
			return nil, err
		}
		total += saved.Size
		ctype := f.ContentType
		if ctype == "" || ctype == "application/octet-stream" {
			if t := mime.TypeByExtension(filepath.Ext(name)); t != "" {
				ctype = t
			} else {
				ctype = http.DetectContentType(sniff)
			}
		}
		out = append(out, savedFile{name: name, ctype: ctype, saved: saved})
	}
	return out, nil
}

// resultFor builds the API response for an existing alert.
func (s *Service) resultFor(ctx context.Context, alertID uuid.UUID) (*IngestResult, error) {
	rows, err := s.Q.ListAlertDeliveries(ctx, alertID)
	if err != nil {
		return nil, err
	}
	res := &IngestResult{AlertID: alertID}
	for _, r := range rows {
		res.Deliveries = append(res.Deliveries, DeliveryInfo{ID: r.ID, Destination: r.DestinationSlug, Channel: core.Kind(r.ConnectionKind).Channel(), Status: string(r.Status)})
	}
	return res, nil
}

func (s *Service) alertIDByIdem(ctx context.Context, project uuid.UUID, key string) uuid.UUID {
	a, err := s.Q.GetAlertByIdempotency(ctx, gen.GetAlertByIdempotencyParams{ProjectID: project, IdempotencyKey: &key})
	if err != nil {
		return uuid.Nil
	}
	return a.ID
}

func (s *Service) publishDelivery(d gen.Delivery) {
	s.Bus.Publish("delivery.updated", map[string]any{"id": d.ID, "alertId": d.AlertID, "connectionId": d.ConnectionID, "status": d.Status, "error": d.LastError})
}

func isUnique(err error) bool {
	var pe *pgconn.PgError
	return errors.As(err, &pe) && pe.Code == "23505"
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
