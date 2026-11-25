package app

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/FunkyScientist/raven/internal/httpx"
)

var httpRequests = prometheus.NewCounterVec(prometheus.CounterOpts{
	Name: "raven_http_requests_total", Help: "HTTP requests by listener, route and status code.",
}, []string{"listener", "route", "code"})

func init() { prometheus.MustRegister(httpRequests) }

// countRequests records requests by chi route pattern (not raw path, to keep cardinality low).
func countRequests(listener string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
			next.ServeHTTP(ww, r)
			route := "other"
			if rc := chi.RouteContext(r.Context()); rc != nil && rc.RoutePattern() != "" {
				route = rc.RoutePattern()
			}
			httpRequests.WithLabelValues(listener, route, strconv.Itoa(ww.Status())).Inc()
		})
	}
}

// dbCollector reads live gauges from Postgres at scrape time.
type dbCollector struct {
	pool      *pgxpool.Pool
	held      *prometheus.Desc
	connState *prometheus.Desc
	jobs      *prometheus.Desc
}

func newDBCollector(pool *pgxpool.Pool) *dbCollector {
	return &dbCollector{
		pool:      pool,
		held:      prometheus.NewDesc("raven_deliveries_held", "Deliveries held per connection.", []string{"connection"}, nil),
		connState: prometheus.NewDesc("raven_connection_status", "1 for the connection's current status.", []string{"connection", "kind", "status"}, nil),
		jobs:      prometheus.NewDesc("raven_river_jobs", "River jobs by kind and state.", []string{"kind", "state"}, nil),
	}
}

func (c *dbCollector) Describe(ch chan<- *prometheus.Desc) {
	ch <- c.held
	ch <- c.connState
	ch <- c.jobs
}

func (c *dbCollector) Collect(ch chan<- prometheus.Metric) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if rows, err := c.pool.Query(ctx, `
		SELECT c.name, c.kind::text, c.status::text, count(d.id)
		FROM connections c LEFT JOIN deliveries d ON d.connection_id = c.id AND d.status = 'held'
		GROUP BY c.id`); err == nil {
		for rows.Next() {
			var name, kind, status string
			var held float64
			if rows.Scan(&name, &kind, &status, &held) == nil {
				ch <- prometheus.MustNewConstMetric(c.held, prometheus.GaugeValue, held, name)
				ch <- prometheus.MustNewConstMetric(c.connState, prometheus.GaugeValue, 1, name, kind, status)
			}
		}
		rows.Close()
	}
	if rows, err := c.pool.Query(ctx, `SELECT kind, state::text, count(*) FROM river.river_job GROUP BY 1, 2`); err == nil {
		for rows.Next() {
			var kind, state string
			var n float64
			if rows.Scan(&kind, &state, &n) == nil {
				ch <- prometheus.MustNewConstMetric(c.jobs, prometheus.GaugeValue, n, kind, state)
			}
		}
		rows.Close()
	}
}

// metricsHandler serves /metrics to a signed-in admin, an allowlisted IP, or loopback.
func (a *App) metricsHandler() http.Handler {
	prometheus.MustRegister(newDBCollector(a.Pool))
	h := promhttp.Handler()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ip := httpx.ClientIP(r.Context())
		allowed := ip.IsLoopback() || a.Admin.SignedIn(r)
		for _, p := range a.Cfg.DashboardAllowIPs {
			if p.Contains(ip) {
				allowed = true
			}
		}
		if !allowed {
			httpx.Error(w, 401, "unauthorized", "metrics need a signed-in session, an allowlisted IP or localhost")
			return
		}
		h.ServeHTTP(w, r)
	})
}
