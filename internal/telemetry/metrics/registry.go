package metrics

import (
	"net/http"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// Registry wraps a Prometheus registry and exposes both the Recorder and HTTP handler.
type Registry struct {
	reg      *prometheus.Registry
	recorder *Recorder
}

// PoolEntry is the minimal projection of a Backend the metrics package needs.
type PoolEntry struct {
	URL   string
	Alive bool
	Conns int64
}

// New builds a Registry with all M5 collectors registered.
func New(poolSnapshot func() []PoolEntry) *Registry {
	reg := prometheus.NewRegistry()
	requests := prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "samo_requests_total",
		Help: "Total proxied requests.",
	}, []string{"backend", "method", "status"})
	requestDuration := prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "samo_request_duration_seconds",
		Help:    "Proxied request duration in seconds.",
		Buckets: prometheus.DefBuckets,
	}, []string{"backend", "method"})
	healthCheckTotal := prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "samo_healthcheck_total",
		Help: "Total active health checks.",
	}, []string{"backend", "result"})
	healthCheckLatency := prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "samo_healthcheck_duration_seconds",
		Help:    "Active health check duration in seconds.",
		Buckets: []float64{.001, .005, .01, .025, .05, .1, .25, .5, 1, 2},
	}, []string{"backend"})
	reloadTotal := prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "samo_config_reload_total",
		Help: "Total config reload attempts.",
	}, []string{"status"})
	passiveEjections := prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "samo_passive_ejections_total",
		Help: "Total passive backend ejections.",
	}, []string{"backend"})
	inFlight := prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "samo_requests_in_flight",
		Help: "Requests currently passing through the middleware chain.",
	})
	buildInfo := prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "samo_build_info",
		Help: "Build information. Always 1.",
	}, []string{"version"})

	reg.MustRegister(
		requests,
		requestDuration,
		healthCheckTotal,
		healthCheckLatency,
		reloadTotal,
		passiveEjections,
		inFlight,
		buildInfo,
		newPoolCollector(poolSnapshot),
	)

	return &Registry{
		reg: reg,
		recorder: &Recorder{
			requests:           requests,
			requestDuration:    requestDuration,
			healthCheckTotal:   healthCheckTotal,
			healthCheckLatency: healthCheckLatency,
			reloadTotal:        reloadTotal,
			passiveEjections:   passiveEjections,
			inFlight:           inFlight,
			buildInfo:          buildInfo,
		},
	}
}

// Recorder returns the application-facing recorder.
func (r *Registry) Recorder() *Recorder { return r.recorder }

// Handler returns the /metrics HTTP handler.
func (r *Registry) Handler() http.Handler {
	return promhttp.HandlerFor(r.reg, promhttp.HandlerOpts{
		EnableOpenMetrics: false,
		Timeout:           5 * time.Second,
	})
}
