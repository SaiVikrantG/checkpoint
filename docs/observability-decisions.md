# Observability Decisions

Design decisions for the Prometheus metrics and pprof implementation (Phases 1 & 3 of the observability plan). Written so future-you can understand *why*, not just *what*.

## Histogram Buckets

```go
[]float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5}
```

The default `prometheus.DefBuckets` are `{.005, .01, .025, .05, .1, .25, .5, 1, 2.5, 5, 10}`. We dropped the 10s bucket because a 10-second web request is a timeout, not a latency bucket worth tracking — if you're hitting 10s you have bigger problems visible in error rates.

The remaining buckets are biased toward sub-100ms, which is where a healthy web app should live. This gives good resolution for P50/P95/P99 calculations in Grafana via `histogram_quantile()`. If most requests land in 5-50ms, the 5ms/10ms/25ms/50ms buckets give you meaningful percentile breakdowns rather than everything collapsing into one bucket.

**What each bucket tells you:**
- 5ms-50ms: database round-trip + serialization. If P50 is here, the app is healthy.
- 100ms-250ms: acceptable for complex queries or cold cache hits.
- 500ms-1s: something is slow — pool contention, missing index, N+1 query.
- 2.5s-5s: near-timeout territory. Investigate immediately.

## Label Cardinality

Labels are `{route, method, status}` only. This is a hard rule, not a suggestion.

**Why route template (`c.Path()`) instead of raw URL (`c.Request().URL.Path`):**
- Raw path includes IDs: `/articles/42`, `/articles/99`, `/articles/100` — each becomes a unique time series. With 1000 articles, that's 1000 series per method per status code.
- Route template is `/articles/:id` — one series per method per status code, regardless of how many articles exist.
- Prometheus stores every unique label combination as a separate time series. High cardinality (many unique values) means: more memory on the Prometheus server, slower queries, and eventual OOM.

**What we explicitly never label with:**
- `user_id`: unbounded cardinality, also a privacy concern in metrics.
- `request_id`: unique per request = infinite cardinality. Use logs for per-request tracing.
- IP address: unbounded, also attacker-controllable (can generate arbitrary IPs to blow up cardinality).
- Raw path: unbounded due to path parameters.

## Metrics Middleware Ordering

The metrics middleware is placed **first** in the middleware chain (before rate limiter, CORS, auth, etc.). This means:

1. **It captures all requests**, including those rejected by the rate limiter or auth. This is intentional — you want to see rate-limited and unauthorized requests in your metrics to understand traffic patterns and attack attempts.
2. **Duration includes all middleware processing**, not just handler time. This matches what the client actually experiences.
3. **Panics are still counted** because the middleware records metrics *after* `next(c)` returns, and Echo's recovery middleware converts panics to errors before they propagate up.

An alternative would be placing it after recovery, so a panic doesn't skip recording. In practice, Echo's recovery middleware catches panics and returns a 500, so the metrics middleware still sees the response. If we put metrics *inside* the chain (say, after auth), we'd miss recording rate-limited or unauthenticated requests.

## Custom Prometheus Registry

We use `prometheus.NewRegistry()` instead of `prometheus.DefaultRegisterer` for a few reasons:

1. **Explicit control**: we know exactly what collectors are registered. No surprise metrics from third-party libraries that register on the default registry.
2. **Testability**: tests can create isolated registries without global state conflicts.
3. **We still get the standard Go metrics**: we explicitly register `GoCollector` and `ProcessCollector` on our custom registry.

The `/metrics` endpoint uses `promhttp.HandlerFor(registry, ...)` instead of `promhttp.Handler()` (which serves the default registry).

## pgx Pool Collector

The pool collector implements `prometheus.Collector` (pull model) rather than pushing gauge values on a timer. This means:

- **No background goroutine** — stats are read on each Prometheus scrape.
- **Always fresh** — no stale values between push intervals.
- **Zero overhead when not scraped** — if Prometheus goes down, the collector does nothing.

**Metrics exposed:**
| Metric | Type | What it tells you |
|--------|------|-------------------|
| `pgx_pool_acquired_conns` | Gauge | Connections currently in use. High = busy. |
| `pgx_pool_idle_conns` | Gauge | Connections sitting idle. Zero under load = pool exhaustion risk. |
| `pgx_pool_total_conns` | Gauge | All connections (acquired + idle + constructing). |
| `pgx_pool_max_conns` | Gauge | Pool size limit. When total_conns == max_conns, new requests wait. |
| `pgx_pool_constructing_conns` | Gauge | Connections being established. Spikes = cold start or reconnect storm. |
| `pgx_pool_acquire_count_total` | Counter | Cumulative acquisitions. Rate = connection throughput. |
| `pgx_pool_acquire_duration_seconds_total` | Counter | Cumulative wait time. Rising rate = pool contention. |
| `pgx_pool_canceled_acquire_count_total` | Counter | Acquires canceled by context (timeout). Non-zero = queries timing out waiting for a connection. |
| `pgx_pool_empty_acquire_count_total` | Counter | Acquires that had to create a new connection. High rate early on = pool warming up. High rate in steady state = connections churning. |

## pprof Route Placement

pprof handlers are mounted at `/debug/pprof/*` on the main Echo router, not on a separate HTTP server. This keeps things simple — one port, one process.

**Security model:** The backend binds to the tailnet interface only. Caddy proxies only specific paths to the public listener. `/debug/pprof/*` is not in that allowlist, so it's reachable only over the tailnet. This is the same trust model used for `/tailnet/*` and `/metrics`.

**Why not `import _ "net/http/pprof"` (the blank import)?** The blank import registers handlers on `http.DefaultServeMux`. Since we're using Echo (not `DefaultServeMux`), those registrations do nothing useful. Instead, we wrap each `pprof.*` handler explicitly with `echo.WrapHandler`. This is more verbose but explicit about what's exposed.

**Named profiles** (`/debug/pprof/heap`, `/debug/pprof/goroutine`, etc.) are handled by the catch-all `/:name` route, which calls `pprof.Index` — the same function Go's default mux uses. The `pprof.Index` handler reads the profile name from the URL path.

## What's NOT Included (and Why)

- **No `/metrics` auth**: The endpoint is behind the tailnet. Adding HTTP basic auth would complicate Prometheus scrape config for no security gain — the network boundary is the auth.
- **No custom metric for rate limit hits**: The existing `RecordRateLimitHit` sends to New Relic. With the metrics middleware counting all requests (including 429s), you can derive rate-limited request counts from `http_requests_total{status="429"}` in Prometheus. No duplicate metric needed.
- **No request size or response size histograms**: These add value for APIs with large payloads. Checkpoint's payloads are small (markdown text, JSON metadata). Can add later if needed.
- **No per-handler metrics**: The middleware approach gives per-route metrics, which is the right granularity. Per-handler metrics would be redundant since each route maps to exactly one handler.
