// Package app wires config, database, queue and HTTP servers together.
package app

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/sync/errgroup"

	"github.com/FunkyScientist/raven/internal/admin"
	"github.com/FunkyScientist/raven/internal/api"
	"github.com/FunkyScientist/raven/internal/attachments"
	"github.com/FunkyScientist/raven/internal/config"
	"github.com/FunkyScientist/raven/internal/core"
	"github.com/FunkyScientist/raven/internal/crypto"
	"github.com/FunkyScientist/raven/internal/db"
	"github.com/FunkyScientist/raven/internal/docs"
	"github.com/FunkyScientist/raven/internal/events"
	"github.com/FunkyScientist/raven/internal/httpx"
	"github.com/FunkyScientist/raven/internal/pipeline"
	"github.com/FunkyScientist/raven/internal/providers"
	"github.com/FunkyScientist/raven/internal/providers/discord"
	"github.com/FunkyScientist/raven/internal/providers/graph"
	"github.com/FunkyScientist/raven/internal/providers/smtp"
	waprov "github.com/FunkyScientist/raven/internal/providers/whatsapp"
	"github.com/FunkyScientist/raven/internal/queue"
	"github.com/FunkyScientist/raven/internal/web"
	"github.com/FunkyScientist/raven/internal/whatsapp"
)

type App struct {
	Cfg   *config.Config
	Log   *slog.Logger
	Pool  *pgxpool.Pool
	Queue *queue.Client
	Bus   *events.Bus
	Admin *admin.Server
	Svc   *pipeline.Service
	API   *api.Server
}

// Run starts Raven and blocks until ctx is cancelled.
func Run(ctx context.Context, cfg *config.Config, log *slog.Logger, version string) error {
	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	unlock, err := db.Lock(ctx, pool)
	if err != nil {
		return err
	}
	defer unlock()

	if err := db.Migrate(ctx, pool, log); err != nil {
		return err
	}

	keys, err := crypto.New(cfg.MasterKey, cfg.MasterKeyOld)
	if err != nil {
		return err
	}
	store, err := attachments.New(cfg.DataDir)
	if err != nil {
		return err
	}
	registry := providers.Registry{
		core.Discord: discord.New(),
		core.SMTP:    smtp.New(),
		core.Graph:   graph.New(),
	}

	a := &App{Cfg: cfg, Log: log, Pool: pool, Bus: events.New()}
	a.Svc = pipeline.New(pool, keys, registry, a.Bus, store, log, pipeline.Limits{
		MaxAttachmentBytes: int64(cfg.MaxAttachmentMB) << 20,
		MaxAlertBytes:      int64(cfg.MaxAlertMB) << 20,
		MaxFiles:           10,
	})
	wa, err := whatsapp.New(ctx, cfg.DatabaseURL, a.Svc, a.Bus, log)
	if err != nil {
		return err
	}
	defer wa.Close()
	registry[core.WhatsApp] = waprov.New(wa)

	a.API = api.New(a.Svc, log)
	a.API.Fetch = api.URLFetcher(attachments.NewFetcher())
	a.Admin = admin.New(admin.Deps{Cfg: cfg, Log: log, Pool: pool, Bus: a.Bus, Svc: a.Svc, WA: wa, Version: version})
	if err := a.Admin.EnsureSetupToken(ctx); err != nil {
		return err
	}

	a.Queue, err = queue.New(queue.Options{Pool: pool, Log: log, Workers: cfg.Workers, Register: a.Svc.Register})
	if err != nil {
		return err
	}
	a.Svc.River = a.Queue
	if err := a.Queue.Start(ctx); err != nil {
		return err
	}
	if err := wa.StartAll(ctx); err != nil {
		log.Warn("whatsapp start", "err", err)
	}

	apiSrv := &http.Server{Addr: cfg.APIAddr, Handler: a.apiRouter(), ReadHeaderTimeout: 10 * time.Second}
	dashSrv := &http.Server{Addr: cfg.DashboardAddr, Handler: a.dashboardRouter(), ReadHeaderTimeout: 10 * time.Second}

	log.Info("raven started", "version", version, "api", cfg.APIAddr, "dashboard", cfg.DashboardAddr)

	g, gctx := errgroup.WithContext(ctx)
	for _, s := range []*http.Server{apiSrv, dashSrv} {
		g.Go(func() error {
			if err := s.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				return err
			}
			return nil
		})
	}
	g.Go(func() error {
		<-gctx.Done()
		log.Info("shutting down")
		sctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_ = apiSrv.Shutdown(sctx)
		_ = dashSrv.Shutdown(sctx)
		qctx, qcancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer qcancel()
		return a.Queue.Stop(qctx)
	})
	return g.Wait()
}

func (a *App) health(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := a.Pool.Ping(ctx); err != nil {
		httpx.JSON(w, http.StatusServiceUnavailable, map[string]any{"ok": false, "db": "unreachable"})
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (a *App) apiRouter() http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID, httpx.RealIP(a.Cfg.TrustedProxies), httpx.Logger(a.Log, "api"), countRequests("api"), middleware.Recoverer, httpx.HSTS)
	r.Get("/healthz", a.health)
	a.API.Mount(r)
	d := docs.Handler(a.Cfg.APIURL.String(), a.Admin.Version, a.Svc.AccentColor)
	r.Handle("/docs", d)
	r.Handle("/docs/static/*", d)
	r.Get("/", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/docs", http.StatusFound) })
	return r
}

func (a *App) dashboardRouter() http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID, httpx.RealIP(a.Cfg.TrustedProxies), httpx.AllowIPs(a.Cfg.DashboardAllowIPs),
		httpx.Logger(a.Log, "dashboard"), countRequests("dashboard"), middleware.Recoverer, httpx.SecurityHeaders)
	r.Get("/healthz", a.health)
	a.Admin.Mount(r)
	if a.Cfg.Metrics {
		r.Handle("/metrics", a.metricsHandler())
	}
	r.Handle("/*", web.Handler())
	return r
}
