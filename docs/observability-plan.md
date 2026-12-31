# Observability & Performance Plan

## Scope

**In scope**
- Prometheus metrics exposed by the backend (`/metrics`), scraped by the VPS Prometheus.
- Grafana dashboard for the backend service.
- Alerts via existing Alertmanager → ntfy.
- pprof endpoint for on-demand profiling.
- A staging LXC in the mancave lab for load testing.
- Load testing with k6 against the staging LXC.
- Optimizing one slow endpoint end-to-end, with a public write-up.

**Out of scope (deferred, noted explicitly)**
- Loki / log aggregation — New Relic already handles log needs. Backlog as a future learning weekend.
- Plausible / Umami / user analytics — low-traffic site, not worth the ops burden yet.
- Tracing (Tempo / OpenTelemetry) — natural next step after metrics + logs are both in place.
- Postgres cluster + Patroni + replication — separate project in the mancave lab backlog.

## Non-negotiable rules

1. **Label cardinality.** Prometheus labels are limited to: route template (`/articles/:id`, never raw path), HTTP method, status code. Never `user_id`, IP, request_id, email, or anything attacker-controllable.
2. **Tailnet-only exposure.** Both `/metrics` and `/debug/pprof` are bound to the tailnet interface, following the same pattern as `/tailnet/*`. Not reachable from the public Caddy listener.
3. **Load testing never hits prod.** Load generation runs against the staging LXC. Prod gets, at most, trickle-rate read probes once the setup is proven elsewhere.
4. **Measure → one change → re-measure.** No batched tuning. Every performance change gets a before/after number.
5. **Public write-up at the end.** The deliverable is the write-up, not the plumbing.

## Phases

### Phase 1 — Metrics on prod backend

Deliverable: `/metrics` endpoint, scraped from VPS Prometheus, one Grafana dashboard with live data.

- Add `github.com/prometheus/client_golang` dependency.
- RED middleware in `internal/middlewares/`:
  - `http_requests_total{route, method, status}` — counter.
  - `http_request_duration_seconds{route, method}` — histogram with sensible buckets for web latency.
  - Route label uses `c.Path()` (template), not `c.Request().URL.Path` (raw).
- Register default Go runtime collectors (free, one line).
- pgx pool collector: wrap `pool.Stat()` as a `prometheus.Collector`, expose acquired/idle/total conns, wait count, wait duration.
- Expose `/metrics` on an internal mux bound to the tailnet listener. Mirror the pattern used for `/tailnet/*` in `router/`.
- Scrape config: add `checkpoint-backend` as a target in the VPS Prometheus config, over the tailnet IP.
- Grafana dashboard rows:
  1. RPS by status (stacked).
  2. Error rate % (5xx / total, with a threshold line).
  3. Latency P50/P95/P99 per route.
  4. DB pool: in-use vs idle, wait duration.
- One-off smoke: curl `/metrics` locally, verify no raw IDs leak into label values.

### Phase 2 — Alerts

Deliverable: three alerts firing to ntfy when the system is actually unhealthy.

- `BackendDown` — `up{job="checkpoint-backend"} == 0` for 2m.
- `BackendHighErrorRate` — 5xx share > 5% for 5m.
- `BackendHighLatency` — P95 > 1s for 10m.
- Route via existing Alertmanager → ntfy config.

### Phase 3 — pprof

Deliverable: on-demand CPU/heap/goroutine/block profiles over the tailnet.

- `import _ "net/http/pprof"` registers handlers on `DefaultServeMux`.
- Mount the default mux at `/debug/pprof/` on the **tailnet-only** listener, never the public one.
- Verify: `go tool pprof -http=:9090 http://<tailnet-ip>:<port>/debug/pprof/profile?seconds=30` renders a flamegraph under light synthetic load.

### Phase 4 — Staging LXC on pve2

Deliverable: a `checkpoint-staging` LXC running backend + fresh Postgres, reachable over the tailnet.

- New LXC on pve2, similar shape to the VPS (CPU/RAM) so numbers roughly transfer.
- Deploy latest backend image (same GHCR tag flow as prod, no auto-deploy).
- Fresh Postgres with seeded test data — not a copy of prod data.
- Add the staging backend as a second Prometheus scrape target so Phase 1's dashboard works for it too.
- This LXC is also the target for the future Postgres performance project.

### Phase 5 — Load test

Deliverable: a baseline + breaking-point run against the staging LXC, with Grafana + pprof captures.

- Install k6 on the HP host (or laptop over tailnet).
- Script: one read-heavy endpoint (`GET /articles/:id` or a list endpoint).
- Baseline run: moderate concurrency, record RPS / P95 / errors from k6 + dashboard.
- Push concurrency until something bends (P95 climbs, errors appear, pool wait spikes).
- While a sustained run is active, grab a CPU profile + heap profile via pprof.
- Reconcile numbers: k6's P95 vs Prometheus's P95 should roughly agree; if not, the metrics are wrong — fix them.

### Phase 6 — Optimize one endpoint, write it up

Deliverable: a blog post / devlog on checkpoint describing the full loop.

- Pick the hottest endpoint from Phase 5.
- Hypothesis from pprof + `pg_stat_statements` + `EXPLAIN ANALYZE`.
- One change (index, cached query, allocation removal, pool tuning — whichever the data implies).
- Re-run the Phase 5 load test, capture the new numbers.
- Write up: endpoint, baseline, what the data showed, the change, after-numbers, what I'd do next.

## Success criteria

- Public URL to a write-up describing the full measure → diagnose → fix → verify loop with real numbers from checkpoint.
- A working Grafana dashboard that stays useful for future work, not just this project.
- A staging LXC that keeps earning its keep (next project: Postgres performance lab).

## Sequencing

Phases are strictly ordered. Each phase is ~1 focused session; don't blur them. Phase 1 is today's work.

## Open questions

- Grafana dashboard: build from scratch vs. start from a community "Go HTTP service" dashboard and edit down. Decide in Phase 1.
- Histogram buckets: default (`DefBuckets`) vs. web-tuned (5ms, 10ms, 25ms, 50ms, 100ms, 250ms, 500ms, 1s, 2.5s, 5s). Lean web-tuned.
- Whether to also expose `/metrics` on an admin endpoint behind auth (belt + suspenders over tailnet binding). Decide in Phase 1.
