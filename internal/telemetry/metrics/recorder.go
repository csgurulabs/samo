package metrics

import (
	"sync/atomic"
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

// Recorder is the application-facing facade over Prometheus collectors.
// All methods are safe for concurrent use. A nil Recorder is a no-op.
type Recorder struct {
	requests           *prometheus.CounterVec
	requestDuration    *prometheus.HistogramVec
	healthCheckTotal   *prometheus.CounterVec
	healthCheckLatency *prometheus.HistogramVec
	reloadTotal        *prometheus.CounterVec
	passiveEjections   *prometheus.CounterVec
	inFlight           prometheus.Gauge
	buildInfo          *prometheus.GaugeVec
}

var defaultRecorder atomic.Pointer[Recorder]

// SetDefault makes r the recorder returned by Default. main calls it once,
// before the middleware chain is built.
func SetDefault(r *Recorder) { defaultRecorder.Store(r) }

// Default returns the recorder set by SetDefault, or nil (a no-op recorder).
func Default() *Recorder { return defaultRecorder.Load() }

// IncInFlight marks a request as entering the middleware chain.
func (r *Recorder) IncInFlight() {
	if r == nil {
		return
	}
	r.inFlight.Inc()
}

// DecInFlight marks a request as leaving the middleware chain.
func (r *Recorder) DecInFlight() {
	if r == nil {
		return
	}
	r.inFlight.Dec()
}

func (r *Recorder) ObserveRequest(backend, method string, status int, dur time.Duration) {
	if r == nil {
		return
	}
	r.requests.WithLabelValues(backend, method, statusString(status)).Inc()
	r.requestDuration.WithLabelValues(backend, method).Observe(dur.Seconds())
}

func (r *Recorder) ObserveHealthCheck(backend string, ok bool, dur time.Duration) {
	if r == nil {
		return
	}
	result := "fail"
	if ok {
		result = "pass"
	}
	r.healthCheckTotal.WithLabelValues(backend, result).Inc()
	r.healthCheckLatency.WithLabelValues(backend).Observe(dur.Seconds())
}

func (r *Recorder) ObserveReload(success bool) {
	if r == nil {
		return
	}
	status := "fail"
	if success {
		status = "success"
	}
	r.reloadTotal.WithLabelValues(status).Inc()
}

func (r *Recorder) ObservePassiveEjection(backend string) {
	if r == nil {
		return
	}
	r.passiveEjections.WithLabelValues(backend).Inc()
}

func (r *Recorder) SetBuildInfo(version string) {
	if r == nil {
		return
	}
	r.buildInfo.WithLabelValues(version).Set(1)
}
