package router

import (
	"net/http"
	"net/http/pprof"

	"github.com/SaiVikrantG/checkpoint/internal/middlewares"
	"github.com/labstack/echo/v4"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// registerObservabilityRoutes mounts /metrics (Prometheus) and /debug/pprof/*
// (Go profiling) on the Echo instance.
//
// These endpoints are safe to expose because the backend binds to the tailnet
// interface only — Caddy never proxies them to the public listener. This is
// the same trust boundary used by /tailnet/*.
func registerObservabilityRoutes(e *echo.Echo, m *middlewares.Middlewares) {
	// Prometheus metrics endpoint. Uses the custom registry from the
	// middlewares package so we get exactly the collectors we registered
	// (HTTP metrics, Go runtime, process, pgx pool) and nothing else.
	e.GET("/metrics", echo.WrapHandler(promhttp.HandlerFor(m.Registry, promhttp.HandlerOpts{
		EnableOpenMetrics: true,
	})))

	// pprof endpoints for on-demand profiling. Each handler is wrapped
	// individually because net/http/pprof registers on DefaultServeMux and
	// we don't want to expose the entire default mux.
	pprofGroup := e.Group("/debug/pprof")
	pprofGroup.GET("", echo.WrapHandler(http.HandlerFunc(pprof.Index)))
	pprofGroup.GET("/", echo.WrapHandler(http.HandlerFunc(pprof.Index)))
	pprofGroup.GET("/cmdline", echo.WrapHandler(http.HandlerFunc(pprof.Cmdline)))
	pprofGroup.GET("/profile", echo.WrapHandler(http.HandlerFunc(pprof.Profile)))
	pprofGroup.GET("/symbol", echo.WrapHandler(http.HandlerFunc(pprof.Symbol)))
	pprofGroup.POST("/symbol", echo.WrapHandler(http.HandlerFunc(pprof.Symbol)))
	pprofGroup.GET("/trace", echo.WrapHandler(http.HandlerFunc(pprof.Trace)))

	// Catch-all for named profiles (heap, goroutine, block, mutex, etc.)
	pprofGroup.GET("/:name", echo.WrapHandler(http.HandlerFunc(pprof.Index)))
}
