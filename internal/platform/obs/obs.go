// Package obs provides structured logging and Prometheus metrics plumbing
// shared by both services (Constitution VI: every failure mode observable).
package obs

import (
	"log/slog"
	"net/http"
	"os"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// NewLogger returns the process-wide structured logger (JSON to stdout).
func NewLogger(service string) *slog.Logger {
	return slog.New(slog.NewJSONHandler(os.Stdout, nil)).With("service", service)
}

// NewRegistry returns a metrics registry pre-populated with process and Go
// runtime collectors.
func NewRegistry() *prometheus.Registry {
	reg := prometheus.NewRegistry()
	reg.MustRegister(
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
	)
	return reg
}

// Handler serves a registry in Prometheus exposition format.
func Handler(reg *prometheus.Registry) http.Handler {
	return promhttp.HandlerFor(reg, promhttp.HandlerOpts{})
}

// LatencyBuckets suit the redirect budgets (SC-002): fine resolution below
// 120ms, coarse above.
var LatencyBuckets = []float64{.001, .0025, .005, .01, .025, .05, .075, .12, .25, .5, 1, 2.5}
