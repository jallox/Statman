package metrics

import (
	"net/http"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

type Metrics struct {
	Registry      *prometheus.Registry
	ChecksTotal   *prometheus.CounterVec
	CheckDuration *prometheus.HistogramVec
	Monitors      prometheus.Gauge
}

func New() *Metrics {
	registry := prometheus.NewRegistry()
	m := &Metrics{
		Registry: registry,
		ChecksTotal: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "statman_checks_total",
			Help: "Total number of executed checks.",
		}, []string{"type", "status"}),
		CheckDuration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "statman_check_duration_seconds",
			Help:    "Duration of executed checks in seconds.",
			Buckets: []float64{0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10, 30},
		}, []string{"type"}),
		Monitors: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "statman_monitors",
			Help: "Current number of monitors.",
		}),
	}
	registry.MustRegister(m.ChecksTotal, m.CheckDuration, m.Monitors)
	return m
}

func (m *Metrics) Handler() http.Handler {
	return promhttp.HandlerFor(m.Registry, promhttp.HandlerOpts{})
}
