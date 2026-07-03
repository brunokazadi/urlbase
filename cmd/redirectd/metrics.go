package main

import (
	"github.com/prometheus/client_golang/prometheus"

	"urlbase/internal/platform/obs"
)

// metrics ships with the first implementation (Principle VI): redirect
// latency partitioned by cache tier validates SC-002's hot/cold budgets.
type metrics struct {
	redirectLatency *prometheus.HistogramVec
	gonePages       *prometheus.CounterVec
	resolveErrors   prometheus.Counter
}

func newMetrics(reg *prometheus.Registry) *metrics {
	m := &metrics{
		redirectLatency: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "urlbase_redirect_duration_seconds",
			Help:    "Redirect resolution latency by answering cache tier (SC-002).",
			Buckets: obs.LatencyBuckets,
		}, []string{"tier"}),
		gonePages: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "urlbase_gone_pages_total",
			Help: "Non-redirect outcomes by effective state (FR-013).",
		}, []string{"state"}),
		resolveErrors: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "urlbase_resolve_errors_total",
			Help: "Failed lookups on the redirect path.",
		}),
	}
	reg.MustRegister(m.redirectLatency, m.gonePages, m.resolveErrors)
	return m
}
