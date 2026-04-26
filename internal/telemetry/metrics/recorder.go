package metrics

import (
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
	buildInfo          *prometheus.GaugeVec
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
