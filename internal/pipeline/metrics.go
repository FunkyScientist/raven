package pipeline

import (
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/FunkyScientist/raven/internal/core"
)

var (
	MetricAlerts = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "raven_alerts_ingested_total", Help: "Alerts accepted by the API.",
	}, []string{"project", "level"})
	MetricDeduped = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "raven_alerts_deduplicated_total", Help: "Alerts suppressed by dedupe.",
	}, []string{"project"})
	metricDeliveries = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "raven_deliveries_total", Help: "Delivery outcomes.",
	}, []string{"kind", "status"})
	metricDuration = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name: "raven_delivery_duration_seconds", Help: "Provider send duration.", Buckets: prometheus.DefBuckets,
	}, []string{"kind"})
)

func init() {
	prometheus.MustRegister(MetricAlerts, MetricDeduped, metricDeliveries, metricDuration)
}

func countDelivery(kind core.Kind, status string) {
	metricDeliveries.WithLabelValues(string(kind), status).Inc()
}

func observeSend(kind core.Kind, d time.Duration) {
	metricDuration.WithLabelValues(string(kind)).Observe(d.Seconds())
}
