// Package admin serves the dashboard's /admin/api.
package admin

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/netip"
	"sync"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/FunkyScientist/raven/internal/auth"
	"github.com/FunkyScientist/raven/internal/config"
	"github.com/FunkyScientist/raven/internal/db/gen"
	"github.com/FunkyScientist/raven/internal/events"
	"github.com/FunkyScientist/raven/internal/httpx"
	"github.com/FunkyScientist/raven/internal/pipeline"
)

type Deps struct {
	Cfg  *config.Config
	Log  *slog.Logger
	Pool *pgxpool.Pool
	Bus  *events.Bus
	Svc  *pipeline.Service
	WA   WhatsApp

	Version string
}

// WhatsApp is the subset of the WhatsApp manager the admin API needs.
type WhatsApp interface {
	Start(ctx context.Context, id uuid.UUID)
	Stop(id uuid.UUID)
	Remove(ctx context.Context, id uuid.UUID)
	Check(ctx context.Context, id uuid.UUID) (gen.Connection, error)
	Link(ctx context.Context, id uuid.UUID, method, phone string) error
	Unlink(ctx context.Context, id uuid.UUID) error
}

type Server struct {
	Deps
	q   *gen.Queries
	api huma.API

	mu         sync.Mutex
	setupToken string
}

const (
	sessionIdle     = 24 * time.Hour
	sessionLifetime = 7 * 24 * time.Hour
	metaPublic      = "public"
	metaAllowStage  = "allowStage" // allows a partial (needs_passkey) session
)

func New(d Deps) *Server {
	s := &Server{Deps: d}
	if d.Pool != nil {
		s.q = gen.New(d.Pool)
	}
	return s
}

// Mount registers the admin API on r under /admin/api.
func (s *Server) Mount(r chi.Router) {
	r.Route("/admin/api", func(r chi.Router) {
		r.Use(s.loadSession, csrf)
		s.api = s.newAPI(r)
		r.Get("/openapi.json", func(w http.ResponseWriter, r *http.Request) {
			if sess := sessionFrom(r.Context()); sess == nil || sess.Stage != "full" {
				httpx.Error(w, 401, "unauthorized", "Sign in required")
				return
			}
			httpx.JSON(w, 200, s.api.OpenAPI())
		})
		r.Get("/events", s.requireFull(s.events))
		r.Get("/attachments/{id}", s.requireFull(s.attachment))
		r.NotFound(func(w http.ResponseWriter, r *http.Request) {
			if sess := sessionFrom(r.Context()); sess == nil || sess.Stage != "full" {
				httpx.Error(w, 401, "unauthorized", "Sign in required")
				return
			}
			httpx.Error(w, 404, "not_found", "Not found")
		})
	})
}

// OpenAPI builds the spec without a database (for codegen).
func OpenAPI() *huma.OpenAPI {
	s := New(Deps{})
	return s.newAPI(chi.NewRouter()).OpenAPI()
}

func (s *Server) newAPI(r chi.Router) huma.API {
	cfg := huma.DefaultConfig("Raven Admin API", "1.0.0")
	cfg.OpenAPIPath = ""
	cfg.DocsPath = ""
	cfg.SchemasPath = ""
	cfg.CreateHooks = nil // no $schema links in responses
	cfg.Servers = []*huma.Server{{URL: "/admin/api"}}
	cfg.Components.SecuritySchemes = map[string]*huma.SecurityScheme{
		"session": {Type: "apiKey", In: "cookie", Name: "raven_session"},
	}
	api := humachi.New(r, cfg)
	api.UseMiddleware(s.denyByDefault(api))

	s.registerAuth(api)
	s.registerProjects(api)
	s.registerAudit(api)
	s.registerSystem(api)
	s.registerSystemSettings(api)
	s.registerAppearance(api)
	s.registerOverview(api)
	s.registerPasskeys(api)
	s.registerConnections(api)
	s.registerWhatsApp(api)
	s.registerDestinations(api)
	s.registerAlerts(api)
	return api
}

// --- sessions ---------------------------------------------------------------

type ctxKey int

const sessKey ctxKey = 1

type Session struct {
	ID      uuid.UUID
	AdminID uuid.UUID
	Stage   string
}

func sessionFrom(ctx context.Context) *Session {
	s, _ := ctx.Value(sessKey).(*Session)
	return s
}

func (s *Server) cookieName() string {
	if s.Cfg != nil && s.Cfg.DashboardURL != nil && s.Cfg.DashboardURL.Scheme == "https" {
		return "__Host-raven_session"
	}
	return "raven_session"
}

func (s *Server) sessionCookie(token string, maxAge int) http.Cookie {
	secure := s.cookieName() == "__Host-raven_session"
	return http.Cookie{
		Name: s.cookieName(), Value: token, Path: "/", MaxAge: maxAge,
		HttpOnly: true, Secure: secure, SameSite: http.SameSiteStrictMode,
	}
}

func (s *Server) loadSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(s.cookieName())
		if err != nil || c.Value == "" {
			next.ServeHTTP(w, r)
			return
		}
		row, err := s.q.GetSessionByHash(r.Context(), auth.HashToken(c.Value))
		if err != nil {
			next.ServeHTTP(w, r)
			return
		}
		if time.Since(row.LastSeenAt) > sessionIdle {
			_ = s.q.DeleteSession(r.Context(), row.ID)
			next.ServeHTTP(w, r)
			return
		}
		if time.Since(row.LastSeenAt) > time.Minute {
			_ = s.q.TouchSession(r.Context(), row.ID)
		}
		sess := &Session{ID: row.ID, AdminID: row.AdminID, Stage: row.Stage}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), sessKey, sess)))
	})
}

func (s *Server) requireFull(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if sess := sessionFrom(r.Context()); sess == nil || sess.Stage != "full" {
			httpx.Error(w, 401, "unauthorized", "Sign in required")
			return
		}
		h(w, r)
	}
}

// denyByDefault rejects every operation that isn't explicitly public.
func (s *Server) denyByDefault(api huma.API) func(huma.Context, func(huma.Context)) {
	return func(ctx huma.Context, next func(huma.Context)) {
		op := ctx.Operation()
		if op.Metadata[metaPublic] == true {
			next(ctx)
			return
		}
		sess := sessionFrom(ctx.Context())
		if sess != nil && (sess.Stage == "full" || (op.Metadata[metaAllowStage] == sess.Stage)) {
			next(ctx)
			return
		}
		_ = huma.WriteErr(api, ctx, http.StatusUnauthorized, "Sign in required")
	}
}

var csrfProt = http.NewCrossOriginProtection()

func csrf(next http.Handler) http.Handler { return csrfProt.Handler(next) }

// --- helpers ----------------------------------------------------------------

func (s *Server) audit(ctx context.Context, action, targetType, targetID string, meta map[string]any) {
	var adminID *uuid.UUID
	if sess := sessionFrom(ctx); sess != nil {
		adminID = &sess.AdminID
	}
	s.auditAs(ctx, adminID, action, targetType, targetID, meta)
}

func (s *Server) auditAs(ctx context.Context, adminID *uuid.UUID, action, targetType, targetID string, meta map[string]any) {
	if meta == nil {
		meta = map[string]any{}
	}
	b, _ := json.Marshal(meta)
	var ip *netip.Addr
	if a := httpx.ClientIP(ctx); a.IsValid() {
		ip = &a
	}
	if err := s.q.InsertAudit(ctx, gen.InsertAuditParams{
		AdminID: adminID, Action: action, TargetType: targetType, TargetID: targetID, Metadata: b, Ip: ip,
	}); err != nil {
		s.Log.Warn("audit insert failed", "err", err, "action", action)
	}
}

func notFound(err error, what string) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return huma.Error404NotFound(what + " not found")
	}
	return err
}

func newID() uuid.UUID { return uuid.Must(uuid.NewV7()) }

func public(op huma.Operation) huma.Operation {
	if op.Metadata == nil {
		op.Metadata = map[string]any{}
	}
	op.Metadata[metaPublic] = true
	return op
}

func secured(op huma.Operation) huma.Operation {
	op.Security = []map[string][]string{{"session": {}}}
	return op
}

// SignedIn reports whether r carries a full admin session (for handlers outside /admin/api).
func (s *Server) SignedIn(r *http.Request) bool {
	signed := false
	s.loadSession(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		sess := sessionFrom(r.Context())
		signed = sess != nil && sess.Stage == "full"
	})).ServeHTTP(nil, r)
	return signed
}
