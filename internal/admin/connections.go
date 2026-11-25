package admin

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/FunkyScientist/raven/internal/core"
	"github.com/FunkyScientist/raven/internal/db/gen"
	"github.com/FunkyScientist/raven/internal/health"
	"github.com/FunkyScientist/raven/internal/jobs"
	"github.com/FunkyScientist/raven/internal/pipeline"
	"github.com/FunkyScientist/raven/internal/providers"
)

type Connection struct {
	ID                    uuid.UUID      `json:"id"`
	Kind                  string         `json:"kind" enum:"smtp,graph,discord,whatsapp"`
	Name                  string         `json:"name"`
	Config                map[string]any `json:"config"`
	SecretSetAt           *time.Time     `json:"secretSetAt,omitempty"`
	Enabled               bool           `json:"enabled"`
	Status                string         `json:"status" enum:"unknown,pending_link,healthy,degraded,disconnected,needs_action,disabled"`
	StatusReason          string         `json:"statusReason"`
	StatusChangedAt       time.Time      `json:"statusChangedAt"`
	LastCheckAt           *time.Time     `json:"lastCheckAt,omitempty"`
	LastHealthyAt         *time.Time     `json:"lastHealthyAt,omitempty"`
	CredentialExpiresAt   *time.Time     `json:"credentialExpiresAt,omitempty"`
	HealthIntervalSeconds int32          `json:"healthIntervalSeconds"`
	NotifyOnStatus        bool           `json:"notifyOnStatus"`
	WaJID                 string         `json:"waJid,omitempty"`
	DestinationCount      int64          `json:"destinationCount"`
	HeldCount             int64          `json:"heldCount"`
	CreatedAt             time.Time      `json:"createdAt"`
}

func toConnection(c gen.Connection) Connection {
	out := Connection{
		ID: c.ID, Kind: string(c.Kind), Name: c.Name, SecretSetAt: c.SecretSetAt, Enabled: c.Enabled,
		Status: string(c.Status), StatusReason: c.StatusReason, StatusChangedAt: c.StatusChangedAt,
		LastCheckAt: c.LastCheckAt, LastHealthyAt: c.LastHealthyAt, CredentialExpiresAt: c.CredentialExpiresAt,
		HealthIntervalSeconds: int32(pipeline.Interval(c).Seconds()), NotifyOnStatus: c.NotifyOnStatus, CreatedAt: c.CreatedAt,
		Config: map[string]any{},
	}
	_ = json.Unmarshal(c.Config, &out.Config)
	if c.WaJid != nil {
		out.WaJID = *c.WaJid
	}
	return out
}

type ConnRef struct {
	ID uuid.UUID `path:"id"`
}

type ConnectionInput struct {
	Kind                string         `json:"kind" enum:"smtp,graph,discord,whatsapp"`
	Name                string         `json:"name" minLength:"1" maxLength:"80"`
	Config              map[string]any `json:"config,omitempty"`
	Secret              map[string]any `json:"secret,omitempty" doc:"Write-only"`
	CredentialExpiresAt *time.Time     `json:"credentialExpiresAt,omitempty"`
}

type ConnectionPatch struct {
	Name                  *string        `json:"name,omitempty" minLength:"1" maxLength:"80"`
	Config                map[string]any `json:"config,omitempty"`
	Secret                map[string]any `json:"secret,omitempty" doc:"Replaces the stored secret; fields left empty keep their old value"`
	Enabled               *bool          `json:"enabled,omitempty"`
	CredentialExpiresAt   *time.Time     `json:"credentialExpiresAt,omitempty"`
	ClearCredentialExpiry bool           `json:"clearCredentialExpiry,omitempty"`
	HealthIntervalSeconds *int32         `json:"healthIntervalSeconds,omitempty" minimum:"0" maximum:"86400"`
	NotifyOnStatus        *bool          `json:"notifyOnStatus,omitempty"`
}

type CheckResult struct {
	OK      bool   `json:"ok"`
	Message string `json:"message"`
}

func (s *Server) connection(ctx context.Context, id uuid.UUID) (gen.Connection, error) {
	c, err := s.q.GetConnection(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return c, huma.Error404NotFound("Connection not found")
	}
	return c, err
}

func marshalMap(m map[string]any) json.RawMessage {
	if m == nil {
		return json.RawMessage(`{}`)
	}
	b, _ := json.Marshal(m)
	return b
}

func (s *Server) registerConnections(api huma.API) {
	tags := []string{"connections"}

	huma.Register(api, secured(huma.Operation{OperationID: "list-connections", Method: "GET", Path: "/connections", Tags: tags}),
		func(ctx context.Context, _ *Empty) (*struct{ Body []Connection }, error) {
			rows, err := s.q.ListConnections(ctx)
			if err != nil {
				return nil, err
			}
			out := make([]Connection, 0, len(rows))
			for _, r := range rows {
				c := toConnection(gen.Connection{
					ID: r.ID, Kind: r.Kind, Name: r.Name, Config: r.Config, SecretSetAt: r.SecretSetAt, Enabled: r.Enabled,
					Status: r.Status, StatusReason: r.StatusReason, StatusChangedAt: r.StatusChangedAt, LastCheckAt: r.LastCheckAt,
					LastHealthyAt: r.LastHealthyAt, ConsecutiveFailures: r.ConsecutiveFailures, HealthIntervalSeconds: r.HealthIntervalSeconds,
					NotifyOnStatus: r.NotifyOnStatus, CredentialExpiresAt: r.CredentialExpiresAt, WaJid: r.WaJid, CreatedAt: r.CreatedAt,
				})
				c.DestinationCount, c.HeldCount = r.DestinationCount, r.HeldCount
				out = append(out, c)
			}
			return &struct{ Body []Connection }{out}, nil
		})

	huma.Register(api, secured(huma.Operation{OperationID: "test-connection", Method: "POST", Path: "/connections/test", Tags: tags,
		Summary: "Check credentials without saving"}),
		func(ctx context.Context, in *struct{ Body ConnectionInput }) (*struct{ Body CheckResult }, error) {
			prov, err := s.Svc.Providers.Get(core.Kind(in.Body.Kind))
			if err != nil {
				return nil, huma.Error422UnprocessableEntity(err.Error())
			}
			cfg, sec := marshalMap(in.Body.Config), marshalMap(in.Body.Secret)
			out := &struct{ Body CheckResult }{}
			if err := prov.ValidateConfig(cfg, sec); err != nil {
				out.Body.Message = err.Error()
				return out, nil
			}
			cctx, cancel := context.WithTimeout(ctx, 30*time.Second)
			defer cancel()
			err = prov.HealthCheck(cctx, &core.Connection{ID: uuid.New(), Kind: core.Kind(in.Body.Kind), Name: in.Body.Name, Config: cfg, Secret: sec})
			if err != nil {
				out.Body.Message = err.Error()
				return out, nil
			}
			out.Body.OK, out.Body.Message = true, "Connected"
			return out, nil
		})

	huma.Register(api, secured(huma.Operation{OperationID: "create-connection", Method: "POST", Path: "/connections", Tags: tags, DefaultStatus: 201}),
		func(ctx context.Context, in *struct{ Body ConnectionInput }) (*struct{ Body Connection }, error) {
			b := in.Body
			kind := core.Kind(b.Kind)
			prov, err := s.Svc.Providers.Get(kind)
			if err != nil {
				return nil, huma.Error422UnprocessableEntity(b.Kind + " connections are not available yet")
			}
			cfg, sec := marshalMap(b.Config), marshalMap(b.Secret)
			if err := prov.ValidateConfig(cfg, sec); err != nil {
				return nil, huma.Error422UnprocessableEntity(err.Error())
			}
			id := newID()
			var enc []byte
			if len(b.Secret) > 0 {
				if enc, err = s.Svc.EncryptSecret(id, sec); err != nil {
					return nil, err
				}
			}
			status := gen.ConnectionStatusUnknown
			if kind == core.WhatsApp {
				status = gen.ConnectionStatusPendingLink
			}
			c, err := s.q.CreateConnection(ctx, gen.CreateConnectionParams{
				ID: id, Kind: gen.ConnectionKind(kind), Name: strings.TrimSpace(b.Name), Config: cfg, SecretEnc: enc,
				Status: status, CredentialExpiresAt: b.CredentialExpiresAt, NotifyOnStatus: true,
			})
			if err != nil {
				return nil, err
			}
			s.audit(ctx, "connection.create", "connection", c.ID.String(), map[string]any{"kind": b.Kind, "name": c.Name})
			if kind != core.WhatsApp {
				_, _ = s.Svc.River.Insert(ctx, jobs.Healthcheck{ConnectionID: c.ID}, nil)
			}
			return &struct{ Body Connection }{toConnection(c)}, nil
		})

	huma.Register(api, secured(huma.Operation{OperationID: "get-connection", Method: "GET", Path: "/connections/{id}", Tags: tags}),
		func(ctx context.Context, in *ConnRef) (*struct{ Body Connection }, error) {
			c, err := s.connection(ctx, in.ID)
			if err != nil {
				return nil, err
			}
			return &struct{ Body Connection }{toConnection(c)}, nil
		})

	huma.Register(api, secured(huma.Operation{OperationID: "update-connection", Method: "PATCH", Path: "/connections/{id}", Tags: tags}),
		func(ctx context.Context, in *struct {
			ConnRef
			Body ConnectionPatch
		}) (*struct{ Body Connection }, error) {
			c, err := s.connection(ctx, in.ID)
			if err != nil {
				return nil, err
			}
			b := in.Body
			prov, err := s.Svc.Providers.Get(core.Kind(c.Kind))
			if err != nil {
				return nil, err
			}
			arg := gen.UpdateConnectionParams{
				ID: c.ID, Name: c.Name, Config: c.Config, Enabled: c.Enabled, CredentialExpiresAt: c.CredentialExpiresAt,
				HealthIntervalSeconds: c.HealthIntervalSeconds, NotifyOnStatus: c.NotifyOnStatus,
			}
			set(&arg.Name, b.Name)
			set(&arg.Enabled, b.Enabled)
			set(&arg.NotifyOnStatus, b.NotifyOnStatus)
			if b.Config != nil {
				arg.Config = marshalMap(b.Config)
			}
			if b.CredentialExpiresAt != nil {
				arg.CredentialExpiresAt = b.CredentialExpiresAt
			}
			if b.ClearCredentialExpiry {
				arg.CredentialExpiresAt = nil
			}
			if b.HealthIntervalSeconds != nil {
				if *b.HealthIntervalSeconds == 0 {
					arg.HealthIntervalSeconds = nil
				} else {
					arg.HealthIntervalSeconds = b.HealthIntervalSeconds
				}
			}

			// merge secret: empty fields keep their old value
			secretChanged := false
			if len(b.Secret) > 0 {
				cur, err := s.Svc.Connection(ctx, c)
				old := map[string]any{}
				if err == nil {
					_ = json.Unmarshal(cur.Secret, &old)
				}
				for k, v := range b.Secret {
					if str, ok := v.(string); ok && str == "" {
						continue
					}
					old[k] = v
					secretChanged = true
				}
				if secretChanged {
					sec := marshalMap(old)
					if err := prov.ValidateConfig(arg.Config, sec); err != nil {
						return nil, huma.Error422UnprocessableEntity(err.Error())
					}
					enc, err := s.Svc.EncryptSecret(c.ID, sec)
					if err != nil {
						return nil, err
					}
					if err := s.q.UpdateConnectionSecret(ctx, gen.UpdateConnectionSecretParams{ID: c.ID, SecretEnc: enc}); err != nil {
						return nil, err
					}
				}
			} else if b.Config != nil && c.Kind != gen.ConnectionKindWhatsapp {
				cur, err := s.Svc.Connection(ctx, c)
				if err == nil {
					if err := prov.ValidateConfig(arg.Config, cur.Secret); err != nil {
						return nil, huma.Error422UnprocessableEntity(err.Error())
					}
				}
			}

			nc, err := s.q.UpdateConnection(ctx, arg)
			if err != nil {
				return nil, err
			}
			meta := map[string]any{"name": nc.Name}
			if secretChanged {
				meta["secret"] = "replaced"
			}
			if b.Enabled != nil {
				meta["enabled"] = *b.Enabled
			}
			s.audit(ctx, "connection.update", "connection", c.ID.String(), meta)

			switch {
			case b.Enabled != nil && !*b.Enabled:
				if c.Kind == gen.ConnectionKindWhatsapp && s.WA != nil {
					s.WA.Stop(c.ID)
				}
				nc, _ = s.Svc.SetStatus(ctx, c.ID, health.Disabled, "turned off", 0)
			case (b.Enabled != nil && *b.Enabled && !c.Enabled) || secretChanged || b.Config != nil:
				if c.Kind == gen.ConnectionKindWhatsapp {
					if !c.Enabled && nc.Enabled {
						nc, _ = s.Svc.SetStatus(ctx, c.ID, health.Unknown, "", 0)
						s.onWhatsAppEnabled(ctx, nc)
					}
				} else if checked, err := s.Svc.Check(ctx, nc); err == nil {
					nc = checked
				}
			}
			return &struct{ Body Connection }{toConnection(nc)}, nil
		})

	huma.Register(api, secured(huma.Operation{OperationID: "delete-connection", Method: "DELETE", Path: "/connections/{id}", Tags: tags, DefaultStatus: 204}),
		func(ctx context.Context, in *ConnRef) (*Empty, error) {
			c, err := s.connection(ctx, in.ID)
			if err != nil {
				return nil, err
			}
			if c.Kind == gen.ConnectionKindWhatsapp {
				s.onWhatsAppDelete(ctx, c)
			}
			if err := s.q.DeleteConnection(ctx, c.ID); err != nil {
				var pe *pgconn.PgError
				if errors.As(err, &pe) && pe.Code == "23503" {
					return nil, huma.Error409Conflict("Remove the destinations that use this connection first")
				}
				return nil, err
			}
			s.audit(ctx, "connection.delete", "connection", c.ID.String(), map[string]any{"name": c.Name, "kind": c.Kind})
			return &Empty{}, nil
		})

	huma.Register(api, secured(huma.Operation{OperationID: "check-connection", Method: "POST", Path: "/connections/{id}/check", Tags: tags}),
		func(ctx context.Context, in *ConnRef) (*struct{ Body Connection }, error) {
			c, err := s.connection(ctx, in.ID)
			if err != nil {
				return nil, err
			}
			if c.Kind == gen.ConnectionKindWhatsapp {
				c, err = s.checkWhatsApp(ctx, c)
			} else {
				c, err = s.Svc.Check(ctx, c)
			}
			if err != nil {
				return nil, err
			}
			return &struct{ Body Connection }{toConnection(c)}, nil
		})

	type StatusEvent struct {
		Status string    `json:"status"`
		Reason string    `json:"reason"`
		At     time.Time `json:"at"`
	}
	huma.Register(api, secured(huma.Operation{OperationID: "connection-history", Method: "GET", Path: "/connections/{id}/history", Tags: tags}),
		func(ctx context.Context, in *ConnRef) (*struct{ Body []StatusEvent }, error) {
			rows, err := s.q.ListConnectionEvents(ctx, gen.ListConnectionEventsParams{ConnectionID: in.ID, Limit: 50})
			if err != nil {
				return nil, err
			}
			out := make([]StatusEvent, 0, len(rows))
			for _, r := range rows {
				out = append(out, StatusEvent{string(r.Status), r.Reason, r.At})
			}
			return &struct{ Body []StatusEvent }{out}, nil
		})

	type LinkedDest struct {
		ID          uuid.UUID `json:"id"`
		Name        string    `json:"name"`
		Slug        string    `json:"slug"`
		ProjectSlug string    `json:"projectSlug"`
		ProjectName string    `json:"projectName"`
		Target      any       `json:"target"`
	}
	huma.Register(api, secured(huma.Operation{OperationID: "connection-destinations", Method: "GET", Path: "/connections/{id}/destinations", Tags: tags}),
		func(ctx context.Context, in *ConnRef) (*struct{ Body []LinkedDest }, error) {
			rows, err := s.q.ListDestinationsByConnection(ctx, in.ID)
			if err != nil {
				return nil, err
			}
			out := make([]LinkedDest, 0, len(rows))
			for _, r := range rows {
				var t any
				_ = json.Unmarshal(r.Target, &t)
				out = append(out, LinkedDest{r.ID, r.Name, r.Slug, r.ProjectSlug, r.ProjectName, t})
			}
			return &struct{ Body []LinkedDest }{out}, nil
		})

	type Held struct {
		ID          uuid.UUID `json:"id"`
		AlertID     uuid.UUID `json:"alertId"`
		Level       string    `json:"level"`
		Subject     string    `json:"subject"`
		Message     string    `json:"message"`
		Project     string    `json:"project"`
		Destination string    `json:"destination"`
		HeldSince   time.Time `json:"heldSince"`
		LastError   string    `json:"lastError"`
	}
	huma.Register(api, secured(huma.Operation{OperationID: "connection-held", Method: "GET", Path: "/connections/{id}/held", Tags: tags}),
		func(ctx context.Context, in *ConnRef) (*struct{ Body []Held }, error) {
			rows, err := s.q.ListHeldDeliveries(ctx, in.ID)
			if err != nil {
				return nil, err
			}
			out := make([]Held, 0, len(rows))
			for _, r := range rows {
				h := Held{ID: r.ID, AlertID: r.AlertID, Level: string(r.AlertLevel), Subject: r.AlertSubject, Message: r.AlertMessage,
					Project: r.ProjectSlug, Destination: r.DestinationName, LastError: r.LastError, HeldSince: r.CreatedAt}
				if r.HeldSince != nil {
					h.HeldSince = *r.HeldSince
				}
				out = append(out, h)
			}
			return &struct{ Body []Held }{out}, nil
		})

	huma.Register(api, secured(huma.Operation{OperationID: "release-held", Method: "POST", Path: "/connections/{id}/release", Tags: tags}),
		func(ctx context.Context, in *ConnRef) (*struct{ Body pipeline.ReleaseResult }, error) {
			if _, err := s.connection(ctx, in.ID); err != nil {
				return nil, err
			}
			res, err := s.Svc.ReleaseHeld(ctx, in.ID, true)
			if err != nil {
				return nil, err
			}
			s.audit(ctx, "connection.release", "connection", in.ID.String(), map[string]any{"released": res.Released, "digested": res.Digested})
			return &struct{ Body pipeline.ReleaseResult }{res}, nil
		})

	huma.Register(api, secured(huma.Operation{OperationID: "connection-targets", Method: "GET", Path: "/connections/{id}/targets", Tags: tags}),
		func(ctx context.Context, in *struct {
			ConnRef
			Refresh bool `query:"refresh"`
		}) (*struct{ Body []providers.Target }, error) {
			c, err := s.connection(ctx, in.ID)
			if err != nil {
				return nil, err
			}
			prov, err := s.Svc.Providers.Get(core.Kind(c.Kind))
			if err != nil {
				return nil, err
			}
			lister, ok := prov.(providers.TargetLister)
			if !ok {
				return &struct{ Body []providers.Target }{[]providers.Target{}}, nil
			}
			conn, err := s.Svc.Connection(ctx, c)
			if err != nil {
				return nil, huma.Error422UnprocessableEntity(err.Error())
			}
			targets, err := lister.ListTargets(ctx, conn, in.Refresh)
			if err != nil {
				return nil, huma.Error422UnprocessableEntity(err.Error())
			}
			return &struct{ Body []providers.Target }{targets}, nil
		})
}

func (s *Server) registerWhatsApp(api huma.API) {
	tags := []string{"connections"}
	type linkIn struct {
		ConnRef
		Body struct {
			Method string `json:"method" enum:"qr,pair_code"`
			Phone  string `json:"phone,omitempty" maxLength:"32"`
		}
	}
	huma.Register(api, secured(huma.Operation{OperationID: "whatsapp-link", Method: "POST", Path: "/connections/{id}/whatsapp/link", Tags: tags,
		Summary: "Start linking; progress arrives over /events"}),
		func(ctx context.Context, in *linkIn) (*Empty, error) {
			c, err := s.connection(ctx, in.ID)
			if err != nil {
				return nil, err
			}
			if c.Kind != gen.ConnectionKindWhatsapp || s.WA == nil {
				return nil, huma.Error422UnprocessableEntity("Not a WhatsApp connection")
			}
			if !c.Enabled {
				return nil, huma.Error422UnprocessableEntity("Turn the connection on first")
			}
			if err := s.WA.Link(context.WithoutCancel(ctx), c.ID, in.Body.Method, in.Body.Phone); err != nil {
				return nil, huma.Error422UnprocessableEntity(err.Error())
			}
			s.audit(ctx, "whatsapp.link_start", "connection", c.ID.String(), map[string]any{"method": in.Body.Method})
			return &Empty{}, nil
		})

	huma.Register(api, secured(huma.Operation{OperationID: "whatsapp-unlink", Method: "POST", Path: "/connections/{id}/whatsapp/unlink", Tags: tags}),
		func(ctx context.Context, in *ConnRef) (*Empty, error) {
			c, err := s.connection(ctx, in.ID)
			if err != nil {
				return nil, err
			}
			if c.Kind != gen.ConnectionKindWhatsapp || s.WA == nil {
				return nil, huma.Error422UnprocessableEntity("Not a WhatsApp connection")
			}
			if err := s.WA.Unlink(ctx, c.ID); err != nil {
				return nil, err
			}
			s.audit(ctx, "whatsapp.unlink", "connection", c.ID.String(), nil)
			return &Empty{}, nil
		})
}

// WhatsApp hooks.
func (s *Server) onWhatsAppEnabled(ctx context.Context, c gen.Connection) {
	if s.WA != nil {
		s.WA.Start(ctx, c.ID)
	}
}

func (s *Server) onWhatsAppDelete(ctx context.Context, c gen.Connection) {
	if s.WA != nil {
		s.WA.Remove(ctx, c.ID)
	}
}

func (s *Server) checkWhatsApp(ctx context.Context, c gen.Connection) (gen.Connection, error) {
	if s.WA == nil {
		return c, nil
	}
	return s.WA.Check(ctx, c.ID)
}
