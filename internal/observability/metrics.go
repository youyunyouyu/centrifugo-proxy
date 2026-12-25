// Package observability provides Prometheus metrics registry and a Zap-based
// structured logger factory. Components accept *Metrics as an optional dependency;
// passing nil means metrics reporting is skipped entirely.
package observability

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

// Metrics bundles every Prometheus metric centrifugo-proxy exposes.
// Use NewMetrics() to register against prometheus.DefaultRegisterer, or
// pass nil to components when metrics are disabled — a nil *Metrics is a
// valid no-op: nil.GRPCRequestsTotal.Add(1) panics, so callers MUST check
// Metrics != nil before recording.
type Metrics struct {
	// gRPC layer.
	GRPCRequestsTotal   *prometheus.CounterVec
	GRPCRequestDuration *prometheus.HistogramVec

	// Handler layer (dispatcher).
	HandlerRequestsTotal   *prometheus.CounterVec
	HandlerRequestDuration *prometheus.HistogramVec

	// NATS publisher.
	NATSPublishTotal    *prometheus.CounterVec
	NATSPublishErrors   *prometheus.CounterVec
	NATSPublishDuration *prometheus.HistogramVec
	NATSConnected       prometheus.Gauge

	// Router / routes.
	RouteMatchedTotal           *prometheus.CounterVec
	RouteUnmatchedTotal         *prometheus.CounterVec
	RoutePublishTargetsTotal    prometheus.Counter
	RoutePublishPartialFailures prometheus.Counter
}

// NewMetrics registers every metric against prometheus.DefaultRegisterer
// and returns the handle. Call exactly once at startup; duplicate calls
// will panic because Prometheus refuses duplicate descriptors on the same
// registry.
func NewMetrics() *Metrics {
	return &Metrics{
		GRPCRequestsTotal: promauto.NewCounterVec(prometheus.CounterOpts{
			Name: "centrifugo_proxy_requests_total",
			Help: "Total number of proxy gRPC requests received.",
		}, []string{"proxy_type", "result"}),

		GRPCRequestDuration: promauto.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "centrifugo_proxy_request_duration_seconds",
			Help:    "Duration of proxy gRPC requests.",
			Buckets: prometheus.DefBuckets,
		}, []string{"proxy_type"}),

		HandlerRequestsTotal: promauto.NewCounterVec(prometheus.CounterOpts{
			Name: "centrifugo_proxy_handler_requests_total",
			Help: "Total number of requests processed per handler.",
		}, []string{"proxy_type", "handler", "result"}),

		HandlerRequestDuration: promauto.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "centrifugo_proxy_handler_duration_seconds",
			Help:    "Duration of handler execution.",
			Buckets: prometheus.DefBuckets,
		}, []string{"proxy_type", "handler"}),

		NATSPublishTotal: promauto.NewCounterVec(prometheus.CounterOpts{
			Name: "centrifugo_proxy_nats_publish_total",
			Help: "Total NATS publish calls.",
		}, []string{"mode", "result"}),

		NATSPublishErrors: promauto.NewCounterVec(prometheus.CounterOpts{
			Name: "centrifugo_proxy_nats_publish_errors_total",
			Help: "Total NATS publish errors.",
		}, []string{"mode"}),

		NATSPublishDuration: promauto.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "centrifugo_proxy_nats_publish_duration_seconds",
			Help:    "Duration of a single NATS publish call.",
			Buckets: prometheus.DefBuckets,
		}, []string{"mode"}),

		NATSConnected: promauto.NewGauge(prometheus.GaugeOpts{
			Name: "centrifugo_proxy_nats_connected",
			Help: "1 when the NATS client is connected, 0 otherwise.",
		}),

		RouteMatchedTotal: promauto.NewCounterVec(prometheus.CounterOpts{
			Name: "centrifugo_proxy_route_matched_total",
			Help: "Total number of route matches.",
		}, []string{"route", "source"}),

		RouteUnmatchedTotal: promauto.NewCounterVec(prometheus.CounterOpts{
			Name: "centrifugo_proxy_route_unmatched_total",
			Help: "Total number of requests that matched no route.",
		}, []string{"source"}),

		RoutePublishTargetsTotal: promauto.NewCounter(prometheus.CounterOpts{
			Name: "centrifugo_proxy_route_publish_targets_total",
			Help: "Total NATS subjects published to through routing.",
		}),

		RoutePublishPartialFailures: promauto.NewCounter(prometheus.CounterOpts{
			Name: "centrifugo_proxy_route_publish_partial_failures_total",
			Help: "Total multi-target publish attempts where some targets failed.",
		}),
	}
}
