package middlewares

import (
	"github.com/SaiVikrantG/checkpoint/internal/server"
	"github.com/newrelic/go-agent/v3/newrelic"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
)

type Middlewares struct {
	Global          *GlobalMiddlewares
	Auth            *AuthMiddleWare
	Tailnet         *TailnetAuthMiddleWare
	ContextEnhancer *ContextEnhancer
	RateLimit       *RateLimitMiddleware
	Tracing         *TracingMiddleware
	Metrics         *MetricsMiddleware
	Registry        *prometheus.Registry
}

func NewMiddlewares(s *server.Server) *Middlewares {
	var nrApp *newrelic.Application
	if s.LoggerService != nil {
		nrApp = s.LoggerService.GetApplication()
	}

	// Use a custom registry so we get the default Go runtime/process
	// collectors without any stale metrics from previous test runs
	// that might have registered on prometheus.DefaultRegisterer.
	reg := prometheus.NewRegistry()
	reg.MustRegister(collectors.NewGoCollector())
	reg.MustRegister(collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}))

	// Register pgx pool collector if the database is available.
	if s.Db != nil && s.Db.Pool != nil {
		reg.MustRegister(NewPgxPoolCollector(s.Db.Pool))
	}

	return &Middlewares{
		Global:          NewGlobalMiddlewares(s),
		Auth:            NewAuthMiddleWare(s),
		Tailnet:         NewTailnetAuthMiddleWare(s),
		ContextEnhancer: NewContextEnhancer(s),
		RateLimit:       NewRateLimitMiddleware(s),
		Tracing:         NewTracingMiddleware(s, nrApp),
		Metrics:         NewMetricsMiddleware(reg),
		Registry:        reg,
	}
}
