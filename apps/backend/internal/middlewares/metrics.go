package middlewares

import (
	"strconv"
	"time"

	"github.com/labstack/echo/v4"
	"github.com/prometheus/client_golang/prometheus"
)

// MetricsMiddleware records Prometheus RED metrics for every HTTP request.
//
// Labels are strictly low-cardinality: route template (c.Path()), HTTP method,
// and status code. Raw paths, user IDs, IPs, and request IDs are never used as
// labels - see docs/observability-decisions.md for rationale.
type MetricsMiddleware struct {
	requestsTotal   *prometheus.CounterVec
	requestDuration *prometheus.HistogramVec
}

// NewMetricsMiddleware creates and registers the HTTP metrics collectors.
// It panics if the collectors are already registered (indicates a programming
// error - there should be exactly one MetricsMiddleware per process).
func NewMetricsMiddleware(reg prometheus.Registerer) *MetricsMiddleware {
	requestsTotal := prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "http_requests_total",
			Help: "Total number of HTTP requests by route, method, and status code.",
		},
		[]string{"route", "method", "status"},
	)

	// Web-tuned histogram buckets: biased toward sub-second latencies that
	// matter for a web app. The default DefBuckets top out at 10s with large
	// gaps in the sub-100ms range where most requests should land.
	requestDuration := prometheus.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "http_request_duration_seconds",
			Help:    "HTTP request duration in seconds by route and method.",
			Buckets: []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5},
		},
		[]string{"route", "method"},
	)

	reg.MustRegister(requestsTotal, requestDuration)

	return &MetricsMiddleware{
		requestsTotal:   requestsTotal,
		requestDuration: requestDuration,
	}
}

// Middleware returns an echo middleware that records request count and duration.
// It must be placed early in the middleware chain (after recovery, before
// business logic) so that it captures the final status code and total latency
// including downstream middleware.
func (m *MetricsMiddleware) Middleware() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			start := time.Now()

			err := next(c)

			// c.Path() returns the route template (e.g. "/articles/:id"), not
			// the raw URL, keeping label cardinality bounded.
			route := c.Path()
			if route == "" {
				route = "unknown"
			}
			method := c.Request().Method
			status := strconv.Itoa(c.Response().Status)

			m.requestsTotal.WithLabelValues(route, method, status).Inc()
			m.requestDuration.WithLabelValues(route, method).Observe(time.Since(start).Seconds())

			return err
		}
	}
}
