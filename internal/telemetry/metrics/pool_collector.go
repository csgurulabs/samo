package metrics

import "github.com/prometheus/client_golang/prometheus"

type poolCollector struct {
	up       *prometheus.Desc
	conns    *prometheus.Desc
	snapshot func() []PoolEntry
}

func newPoolCollector(snapshot func() []PoolEntry) *poolCollector {
	return &poolCollector{
		up: prometheus.NewDesc("samo_backend_up", "Backend health (1=alive, 0=down)",
			[]string{"backend"}, nil),
		conns: prometheus.NewDesc("samo_active_connections", "Active connections per backend",
			[]string{"backend"}, nil),
		snapshot: snapshot,
	}
}

func (c *poolCollector) Describe(ch chan<- *prometheus.Desc) {
	ch <- c.up
	ch <- c.conns
}

func (c *poolCollector) Collect(ch chan<- prometheus.Metric) {
	if c.snapshot == nil {
		return
	}
	for _, e := range c.snapshot() {
		up := 0.0
		if e.Alive {
			up = 1
		}
		ch <- prometheus.MustNewConstMetric(c.up, prometheus.GaugeValue, up, e.URL)
		ch <- prometheus.MustNewConstMetric(c.conns, prometheus.GaugeValue, float64(e.Conns), e.URL)
	}
}
