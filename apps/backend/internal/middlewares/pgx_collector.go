package middlewares

import (
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"
)

// PgxPoolCollector exposes pgxpool.Stat() as Prometheus gauges. It implements
// prometheus.Collector so the metrics are read on each scrape (pull model),
// avoiding the need for a background goroutine.
type PgxPoolCollector struct {
	pool *pgxpool.Pool

	acquiredConns        *prometheus.Desc
	idleConns            *prometheus.Desc
	totalConns           *prometheus.Desc
	maxConns             *prometheus.Desc
	constructingConns    *prometheus.Desc
	acquireCount         *prometheus.Desc
	acquireDuration      *prometheus.Desc
	canceledAcquireCount *prometheus.Desc
	emptyAcquireCount    *prometheus.Desc
}

// NewPgxPoolCollector creates a collector that reads pool stats on every
// Prometheus scrape. Register it with prometheus.Register(collector).
func NewPgxPoolCollector(pool *pgxpool.Pool) *PgxPoolCollector {
	return &PgxPoolCollector{
		pool: pool,
		acquiredConns: prometheus.NewDesc(
			"pgx_pool_acquired_conns",
			"Number of currently acquired connections in the pool.",
			nil, nil,
		),
		idleConns: prometheus.NewDesc(
			"pgx_pool_idle_conns",
			"Number of currently idle connections in the pool.",
			nil, nil,
		),
		totalConns: prometheus.NewDesc(
			"pgx_pool_total_conns",
			"Total number of connections in the pool (acquired + idle + constructing).",
			nil, nil,
		),
		maxConns: prometheus.NewDesc(
			"pgx_pool_max_conns",
			"Maximum number of connections allowed in the pool.",
			nil, nil,
		),
		constructingConns: prometheus.NewDesc(
			"pgx_pool_constructing_conns",
			"Number of connections currently being established.",
			nil, nil,
		),
		acquireCount: prometheus.NewDesc(
			"pgx_pool_acquire_count_total",
			"Cumulative count of successful connection acquisitions from the pool.",
			nil, nil,
		),
		acquireDuration: prometheus.NewDesc(
			"pgx_pool_acquire_duration_seconds_total",
			"Cumulative time spent acquiring connections from the pool.",
			nil, nil,
		),
		canceledAcquireCount: prometheus.NewDesc(
			"pgx_pool_canceled_acquire_count_total",
			"Cumulative count of acquires canceled by context.",
			nil, nil,
		),
		emptyAcquireCount: prometheus.NewDesc(
			"pgx_pool_empty_acquire_count_total",
			"Cumulative count of acquires that had to create a new connection.",
			nil, nil,
		),
	}
}

// Describe sends all descriptor metadata to the channel.
func (c *PgxPoolCollector) Describe(ch chan<- *prometheus.Desc) {
	ch <- c.acquiredConns
	ch <- c.idleConns
	ch <- c.totalConns
	ch <- c.maxConns
	ch <- c.constructingConns
	ch <- c.acquireCount
	ch <- c.acquireDuration
	ch <- c.canceledAcquireCount
	ch <- c.emptyAcquireCount
}

// Collect reads pool.Stat() and sends current values.
func (c *PgxPoolCollector) Collect(ch chan<- prometheus.Metric) {
	stat := c.pool.Stat()

	ch <- prometheus.MustNewConstMetric(c.acquiredConns, prometheus.GaugeValue, float64(stat.AcquiredConns()))
	ch <- prometheus.MustNewConstMetric(c.idleConns, prometheus.GaugeValue, float64(stat.IdleConns()))
	ch <- prometheus.MustNewConstMetric(c.totalConns, prometheus.GaugeValue, float64(stat.TotalConns()))
	ch <- prometheus.MustNewConstMetric(c.maxConns, prometheus.GaugeValue, float64(stat.MaxConns()))
	ch <- prometheus.MustNewConstMetric(c.constructingConns, prometheus.GaugeValue, float64(stat.ConstructingConns()))
	ch <- prometheus.MustNewConstMetric(c.acquireCount, prometheus.CounterValue, float64(stat.AcquireCount()))
	ch <- prometheus.MustNewConstMetric(c.acquireDuration, prometheus.CounterValue, stat.AcquireDuration().Seconds())
	ch <- prometheus.MustNewConstMetric(c.canceledAcquireCount, prometheus.CounterValue, float64(stat.CanceledAcquireCount()))
	ch <- prometheus.MustNewConstMetric(c.emptyAcquireCount, prometheus.CounterValue, float64(stat.EmptyAcquireCount()))
}
