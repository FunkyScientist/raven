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
	"github.com/FunkyScientist/raven/internal/config"
	"github.com/FunkyScientist/raven/internal/db"
	"github.com/FunkyScientist/raven/internal/events"
	"github.com/FunkyScientist/raven/internal/httpx"
	"github.com/FunkyScientist/raven/internal/queue"
	"github.com/FunkyScientist/raven/internal/web"
)

type App struct {
	Cfg   *config.Config
	Log   *slog.Logger
	Pool  *pgxpool.Pool
	Queue *queue.Client
	Bus   *events.Bus
	Admin *admin.Server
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

	a := &App{Cfg: cfg, Log: log, Pool: pool, Bus: events.New()}
	a.Admin = admin.New(admin.Deps{Cfg: cfg, Log: log, Pool: pool, Bus: a.Bus, Version: version})
	if err := a.Admin.EnsureSetupToken(ctx); err != nil {
		return err
	}

	a.Queue, err = queue.New(queue.Options{Pool: pool, Log: log, Workers: cfg.Workers})
	if err != nil {
		return err
	}
	if err := a.Queue.Start(ctx); err != nil {
		return err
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
	r.Use(middleware.RequestID, httpx.RealIP(a.Cfg.TrustedProxies), httpx.Logger(a.Log, "api"), middleware.Recoverer)
	r.Get("/healthz", a.health)
	return r
}

func (a *App) dashboardRouter() http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID, httpx.RealIP(a.Cfg.TrustedProxies), httpx.AllowIPs(a.Cfg.DashboardAllowIPs),
		httpx.Logger(a.Log, "dashboard"), middleware.Recoverer, httpx.SecurityHeaders)
	r.Get("/healthz", a.health)
	a.Admin.Mount(r)
	r.Handle("/*", web.Handler())
	return r
}
