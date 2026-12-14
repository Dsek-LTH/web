package metrics

import (
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"
)

var (
	poolConnections = prometheus.NewDesc(
		"db_pool_connections",
		"Connections in the Postgres pool, by state (acquired, idle, constructing)",
		[]string{"state"}, nil,
	)
	poolMaxConnections = prometheus.NewDesc(
		"db_pool_max_connections",
		"The most connections the Postgres pool may open",
		nil, nil,
	)
	poolAcquires = prometheus.NewDesc(
		"db_pool_acquires_total",
		"Connections taken from the Postgres pool",
		nil, nil,
	)
	poolEmptyAcquires = prometheus.NewDesc(
		"db_pool_empty_acquires_total",
		"Connections taken from the Postgres pool that had to wait, because none was idle",
		nil, nil,
	)
	poolEmptyAcquireWait = prometheus.NewDesc(
		"db_pool_empty_acquire_wait_seconds_total",
		"Time spent waiting for a connection when none was idle",
		nil, nil,
	)
	poolCanceledAcquires = prometheus.NewDesc(
		"db_pool_canceled_acquires_total",
		"Waits for a connection that ended because the request was canceled",
		nil, nil,
	)
)

// poolCollector reads the pool's own counters on every scrape, so nothing
// has to be counted on the query path.
type poolCollector struct {
	pool *pgxpool.Pool
}

func (c poolCollector) Describe(descriptions chan<- *prometheus.Desc) {
	descriptions <- poolConnections
	descriptions <- poolMaxConnections
	descriptions <- poolAcquires
	descriptions <- poolEmptyAcquires
	descriptions <- poolEmptyAcquireWait
	descriptions <- poolCanceledAcquires
}

func (c poolCollector) Collect(collected chan<- prometheus.Metric) {
	stat := c.pool.Stat()
	gauge := func(desc *prometheus.Desc, value int32, labels ...string) {
		collected <- prometheus.MustNewConstMetric(
			desc, prometheus.GaugeValue, float64(value), labels...)
	}
	counter := func(desc *prometheus.Desc, value float64) {
		collected <- prometheus.MustNewConstMetric(desc, prometheus.CounterValue, value)
	}
	gauge(poolConnections, stat.AcquiredConns(), "acquired")
	gauge(poolConnections, stat.IdleConns(), "idle")
	gauge(poolConnections, stat.ConstructingConns(), "constructing")
	gauge(poolMaxConnections, stat.MaxConns())
	counter(poolAcquires, float64(stat.AcquireCount()))
	counter(poolEmptyAcquires, float64(stat.EmptyAcquireCount()))
	counter(poolEmptyAcquireWait, stat.EmptyAcquireWaitTime().Seconds())
	counter(poolCanceledAcquires, float64(stat.CanceledAcquireCount()))
}

// RegisterPool exports the Postgres pool's connection counts and waits, for
// the Website dashboard's database panels.
func RegisterPool(pool *pgxpool.Pool) error {
	if err := registry.Register(poolCollector{pool: pool}); err != nil {
		return fmt.Errorf("metrics: register pool: %w", err)
	}
	return nil
}
