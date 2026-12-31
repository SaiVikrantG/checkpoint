package router

import (
	"net/http"

	handler "github.com/SaiVikrantG/checkpoint/internal/handlers"
	middleware "github.com/SaiVikrantG/checkpoint/internal/middlewares"
	"github.com/SaiVikrantG/checkpoint/internal/server"
	"github.com/SaiVikrantG/checkpoint/internal/service"
	"github.com/labstack/echo/v4"
	echoMiddleware "github.com/labstack/echo/v4/middleware"
	"golang.org/x/time/rate"
)

func NewRouter(s *server.Server, h *handler.Handlers, services *service.Services) *echo.Echo {
	middlewares := middleware.NewMiddlewares(s)

	router := echo.New()

	router.HTTPErrorHandler = middlewares.Global.GlobalErrorHandler

	// global middlewares

	// TODO: Can implement this in redis because this is an in memory store - any crash would
	//  cause the in memory store to go away and also crash the service. Uses token bucket algorithm.
	//This part can cause a problem if traffic somewhat increases ig. Need to research more
	router.Use(
		middlewares.Metrics.Middleware(),
		echoMiddleware.RateLimiterWithConfig(echoMiddleware.RateLimiterConfig{
			Store: echoMiddleware.NewRateLimiterMemoryStore(rate.Limit(s.Config.Server.RateLimitPerSecond)),
			DenyHandler: func(c echo.Context, identifier string, err error) error {
				// Record rate limit hit metrics
				if rateLimitMiddleware := middlewares.RateLimit; rateLimitMiddleware != nil {
					rateLimitMiddleware.RecordRateLimitHit(c.Path())
				}

				s.Logger.Warn().
					Str("request_id", middleware.GetRequestID(c)).
					Str("identifier", identifier).
					Str("path", c.Path()).
					Str("method", c.Request().Method).
					Str("ip", c.RealIP()).
					Msg("rate limit exceeded")

				return echo.NewHTTPError(http.StatusTooManyRequests, "Rate limit exceeded")
			},
		}),
		middlewares.Global.CORS(),
		middlewares.Global.Secure(),
		middleware.RequestID(),
		middlewares.Tracing.NewRelicMiddleware(),
		middlewares.Tracing.EnhanceTracing(),
		middlewares.Auth.OptionalAuth,
		middlewares.ContextEnhancer.EnhanceContext(),
		middlewares.Global.RequestLogger(),
		middlewares.Global.Recover(),
	)

	// register system routes
	registerSystemRoutes(router, h)

	// register tailnet-trusted routes (top-level, not under /api/v1): the
	// Obsidian plugin talks to these over the tailnet, so Caddy must block
	// /tailnet/* on the public listener.
	registerTailnetRoutes(router, h, middlewares.Tailnet)

	// Observability endpoints — mounted alongside tailnet routes. The backend
	// is bound to the tailnet interface so these are not publicly reachable;
	// Caddy blocks everything except the public API paths.
	registerObservabilityRoutes(router, middlewares)

	// register versioned routes
	v1 := router.Group("/api/v1")

	registerProjectRoutes(v1, h, middlewares.Auth)
	registerArticleRoutes(v1, h, middlewares.Auth)
	registerDevlogRoutes(v1, h, middlewares.Auth)
	registerWebhookRoutes(v1, h)
	registerSettingsRoutes(v1, h, middlewares.Auth)

	return router
}
