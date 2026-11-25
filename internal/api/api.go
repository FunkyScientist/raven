// Package api serves the public alert API (/v1) on the API listener.
package api

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/FunkyScientist/raven/internal/auth"
	"github.com/FunkyScientist/raven/internal/core"
	"github.com/FunkyScientist/raven/internal/db/gen"
	"github.com/FunkyScientist/raven/internal/httpx"
	"github.com/FunkyScientist/raven/internal/pipeline"
)

type Server struct {
	S        *pipeline.Service
	Log      *slog.Logger
	Fetch    func(ctx context.Context, url string, limit int64) (pipeline.File, error)
	MaxAlert int64

	mu      sync.Mutex
	touched map[uuid.UUID]time.Time
}

func New(s *pipeline.Service, log *slog.Logger) *Server {
	return &Server{S: s, Log: log, MaxAlert: s.Limits.MaxAlertBytes, touched: map[uuid.UUID]time.Time{}}
}

type ctxKey int

const (
	projectKey ctxKey = iota
	keyIDKey
)

func (a *Server) Mount(r chi.Router) {
	r.Route("/v1", func(r chi.Router) {
		r.Use(a.authenticate)
		r.Post("/alerts", a.createAlert)
		r.Get("/alerts/{id}", a.getAlert)
		r.Get("/destinations", a.destinations)
		r.Get("/ping", a.ping)
	})
}

func (a *Server) authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := strings.TrimSpace(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
		if key == "" || key == r.Header.Get("Authorization") {
			key = strings.TrimSpace(r.Header.Get("X-Raven-Key"))
		}
		if !strings.HasPrefix(key, "rvn_") {
			httpx.Error(w, 401, "unauthorized", "missing or invalid API key")
			return
		}
		k, err := a.S.Q.GetAPIKeyByHash(r.Context(), auth.HashToken(key))
		if err != nil || k.RevokedAt != nil {
			httpx.Error(w, 401, "unauthorized", "missing, invalid or revoked API key")
			return
		}
		p, err := a.S.Q.GetProject(r.Context(), k.ProjectID)
		if err != nil {
			httpx.Error(w, 401, "unauthorized", "project not found")
			return
		}
		a.touch(k.ID)
		ctx := context.WithValue(r.Context(), projectKey, p)
		ctx = context.WithValue(ctx, keyIDKey, k.ID)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// touch updates last_used_at at most once a minute per key.
func (a *Server) touch(id uuid.UUID) {
	a.mu.Lock()
	last := a.touched[id]
	due := time.Since(last) > time.Minute
	if due {
		a.touched[id] = time.Now()
	}
	a.mu.Unlock()
	if due {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = a.S.Q.TouchAPIKey(ctx, id)
		}()
	}
}

func project(r *http.Request) gen.Project { return r.Context().Value(projectKey).(gen.Project) }

type attachmentIn struct {
	Filename      string `json:"filename"`
	ContentType   string `json:"contentType"`
	ContentBase64 string `json:"contentBase64"`
	URL           string `json:"url"`
}

type alertIn struct {
	Level        string         `json:"level"`
	Subject      string         `json:"subject"`
	Message      string         `json:"message"`
	Format       string         `json:"format"`
	Tags         []string       `json:"tags"`
	Channels     []string       `json:"channels"`
	Destinations []string       `json:"destinations"`
	Attachments  []attachmentIn `json:"attachments"`
	Metadata     map[string]any `json:"metadata"`
	DedupeKey    string         `json:"dedupeKey"`
	ExpiresIn    string         `json:"expiresIn"`
}

func (a *Server) createAlert(w http.ResponseWriter, r *http.Request) {
	p := project(r)
	if !p.Enabled {
		httpx.Error(w, 403, "project_disabled", "project is disabled")
		return
	}
	// base64 inflates by ~4/3; allow some headroom for JSON
	r.Body = http.MaxBytesReader(w, r.Body, a.MaxAlert*4/3+(1<<20))

	var in alertIn
	var files []pipeline.File
	ct, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	switch ct {
	case "multipart/form-data":
		if err := r.ParseMultipartForm(8 << 20); err != nil {
			a.bodyErr(w, err)
			return
		}
		defer r.MultipartForm.RemoveAll()
		if err := json.Unmarshal([]byte(r.FormValue("payload")), &in); err != nil {
			httpx.Error(w, 400, "invalid_json", "payload field must be JSON: "+err.Error())
			return
		}
		for _, fh := range r.MultipartForm.File["file"] {
			f, err := fh.Open()
			if err != nil {
				httpx.Error(w, 400, "invalid_file", "can't read uploaded file")
				return
			}
			defer f.Close()
			files = append(files, pipeline.File{Filename: fh.Filename, ContentType: fh.Header.Get("Content-Type"), Reader: f})
		}
	case "application/json", "":
		dec := json.NewDecoder(r.Body)
		if err := dec.Decode(&in); err != nil {
			a.bodyErr(w, err)
			return
		}
	default:
		httpx.Error(w, 415, "unsupported_media_type", "use application/json or multipart/form-data")
		return
	}

	for i, at := range in.Attachments {
		switch {
		case at.ContentBase64 != "":
			data, err := base64.StdEncoding.DecodeString(at.ContentBase64)
			if err != nil {
				httpx.Error(w, 400, "invalid_attachment", fmt.Sprintf("attachments[%d].contentBase64 is not valid base64", i))
				return
			}
			files = append(files, pipeline.File{Filename: at.Filename, ContentType: at.ContentType, Reader: bytes.NewReader(data)})
		case at.URL != "":
			if a.Fetch == nil {
				httpx.Error(w, 422, "invalid_attachment", "URL attachments are not supported")
				return
			}
			f, err := a.Fetch(r.Context(), at.URL, a.S.Limits.MaxAttachmentBytes)
			if err != nil {
				httpx.Error(w, 422, "attachment_fetch_failed", fmt.Sprintf("attachments[%d]: %v", i, err))
				return
			}
			if at.Filename != "" {
				f.Filename = at.Filename
			}
			if at.ContentType != "" {
				f.ContentType = at.ContentType
			}
			files = append(files, f)
		default:
			httpx.Error(w, 400, "invalid_attachment", fmt.Sprintf("attachments[%d] needs contentBase64 or url", i))
			return
		}
	}

	var expires time.Duration
	if in.ExpiresIn != "" {
		d, err := ParseDuration(in.ExpiresIn)
		if err != nil || d <= 0 {
			httpx.Error(w, 400, "invalid_expires_in", `expiresIn must be a duration like "30m", "2h" or "1d"`)
			return
		}
		expires = d
	}

	kid := r.Context().Value(keyIDKey).(uuid.UUID)
	res, err := a.S.Ingest(r.Context(), pipeline.IngestInput{
		Project: p, APIKeyID: &kid, Level: in.Level, Subject: in.Subject, Message: in.Message, Format: in.Format,
		Tags: in.Tags, Channels: in.Channels, Destinations: in.Destinations, Metadata: in.Metadata,
		DedupeKey: strings.TrimSpace(in.DedupeKey), IdempotencyKey: strings.TrimSpace(r.Header.Get("Idempotency-Key")),
		ExpiresIn: expires, SourceIP: httpx.ClientIP(r.Context()), Files: files,
	})
	if err != nil {
		a.ingestErr(w, err)
		return
	}
	switch {
	case res.Deduplicated:
		pipeline.MetricDeduped.WithLabelValues(p.Slug).Inc()
		httpx.JSON(w, 200, map[string]any{"alertId": res.AlertID, "deduplicated": true, "count": res.Count})
	case res.Existing:
		httpx.JSON(w, 200, res)
	default:
		pipeline.MetricAlerts.WithLabelValues(p.Slug, levelOr(in.Level)).Inc()
		httpx.JSON(w, 202, res)
	}
}

func levelOr(l string) string {
	if l == "" {
		return "info"
	}
	return l
}

func (a *Server) bodyErr(w http.ResponseWriter, err error) {
	var mbe *http.MaxBytesError
	if errors.As(err, &mbe) {
		httpx.Error(w, 413, "too_large", "request body is over the size limit")
		return
	}
	httpx.Error(w, 400, "invalid_json", "malformed request body: "+err.Error())
}

func (a *Server) ingestErr(w http.ResponseWriter, err error) {
	var ie *pipeline.IngestError
	if errors.As(err, &ie) {
		if ie.RetryAfter > 0 {
			w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(ie.RetryAfter.Seconds()))))
		}
		httpx.Error(w, ie.Status, ie.Code, ie.Message, ie.Extra)
		return
	}
	a.Log.Error("ingest failed", "err", err)
	httpx.Error(w, 500, "internal", "internal error")
}

func (a *Server) getAlert(w http.ResponseWriter, r *http.Request) {
	p := project(r)
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, 404, "not_found", "alert not found")
		return
	}
	al, err := a.S.Q.GetAlert(r.Context(), id)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && al.ProjectID != p.ID) {
		httpx.Error(w, 404, "not_found", "alert not found")
		return
	} else if err != nil {
		httpx.Error(w, 500, "internal", "internal error")
		return
	}
	rows, err := a.S.Q.ListAlertDeliveries(r.Context(), id)
	if err != nil {
		httpx.Error(w, 500, "internal", "internal error")
		return
	}
	type dl struct {
		ID          uuid.UUID  `json:"id"`
		Destination string     `json:"destination"`
		Channel     string     `json:"channel"`
		Status      string     `json:"status"`
		Attempts    int32      `json:"attempts"`
		Error       string     `json:"error,omitempty"`
		SentAt      *time.Time `json:"sentAt,omitempty"`
	}
	out := make([]dl, 0, len(rows))
	for _, d := range rows {
		out = append(out, dl{d.ID, d.DestinationSlug, core.Kind(d.ConnectionKind).Channel(), string(d.Status), d.Attempts, d.LastError, d.SentAt})
	}
	httpx.JSON(w, 200, map[string]any{
		"id": al.ID, "level": al.Level, "subject": al.Subject, "message": al.Message, "tags": al.Tags,
		"createdAt": al.CreatedAt, "deliveries": out,
	})
}

func (a *Server) destinations(w http.ResponseWriter, r *http.Request) {
	rows, err := a.S.Q.ListDestinations(r.Context(), project(r).ID)
	if err != nil {
		httpx.Error(w, 500, "internal", "internal error")
		return
	}
	type d struct {
		Slug      string `json:"slug"`
		Name      string `json:"name"`
		Channel   string `json:"channel"`
		Provider  string `json:"provider"` // smtp, graph, discord, whatsapp
		IsDefault bool   `json:"isDefault"`
		MinLevel  string `json:"minLevel"`
		// Status is the connection's health. Alerts to a destination that isn't
		// "healthy" are still accepted: they're held and sent when it recovers.
		Status    string `json:"status"`
		Available bool   `json:"available"`
	}
	type ch struct {
		Channel      string   `json:"channel"`
		Available    bool     `json:"available"`
		Destinations []string `json:"destinations"`
	}
	out := []d{}
	channels := []*ch{}
	byChannel := map[string]*ch{}
	for _, x := range rows {
		if !x.Enabled || !x.ConnectionEnabled {
			continue
		}
		channel := core.Kind(x.ConnectionKind).Channel()
		up := x.ConnectionStatus == gen.ConnectionStatusHealthy || x.ConnectionStatus == gen.ConnectionStatusDegraded
		out = append(out, d{x.Slug, x.Name, channel, string(x.ConnectionKind), x.IsDefault, string(x.MinLevel), string(x.ConnectionStatus), up})
		c, ok := byChannel[channel]
		if !ok {
			c = &ch{Channel: channel}
			byChannel[channel] = c
			channels = append(channels, c)
		}
		c.Available = c.Available || up
		c.Destinations = append(c.Destinations, x.Slug)
	}
	p := project(r)
	httpx.JSON(w, 200, map[string]any{
		"project":      map[string]any{"slug": p.Slug, "name": p.Name, "enabled": p.Enabled, "defaultFormat": p.DefaultFormat},
		"channels":     channels,
		"destinations": out,
	})
}

func (a *Server) ping(w http.ResponseWriter, r *http.Request) {
	httpx.JSON(w, 200, map[string]any{"project": project(r).Slug, "ok": true})
}

// ParseDuration accepts Go durations plus a "d" (days) unit.
func ParseDuration(s string) (time.Duration, error) {
	s = strings.TrimSpace(s)
	if strings.HasSuffix(s, "d") {
		n, err := strconv.ParseFloat(strings.TrimSuffix(s, "d"), 64)
		if err != nil {
			return 0, err
		}
		return time.Duration(n * float64(24*time.Hour)), nil
	}
	return time.ParseDuration(s)
}
