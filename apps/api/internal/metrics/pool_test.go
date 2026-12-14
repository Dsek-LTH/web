package metrics

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"
)

func TestPoolCollectorExportsEveryMetric(t *testing.T) {
	// pgxpool connects lazily, so the pool's counters can be read without
	// a database.
	pool, err := pgxpool.New(context.Background(), "postgres://localhost:1/none?pool_max_conns=7")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	registry := prometheus.NewPedanticRegistry()
	registry.MustRegister(poolCollector{pool: pool})
	families, err := registry.Gather()
	if err != nil {
		t.Fatal(err)
	}
	series := map[string]int{}
	for _, family := range families {
		series[family.GetName()] = len(family.GetMetric())
	}

	for _, tc := range []struct {
		name string
		want int
	}{
		{"db_pool_connections", 3},
		{"db_pool_max_connections", 1},
		{"db_pool_acquires_total", 1},
		{"db_pool_empty_acquires_total", 1},
		{"db_pool_empty_acquire_wait_seconds_total", 1},
		{"db_pool_canceled_acquires_total", 1},
	} {
		if got := series[tc.name]; got != tc.want {
			t.Errorf("%s: %d series, want %d", tc.name, got, tc.want)
		}
	}
	for _, family := range families {
		if family.GetName() == "db_pool_max_connections" {
			if got := family.GetMetric()[0].GetGauge().GetValue(); got != 7 {
				t.Errorf("db_pool_max_connections = %v, want 7", got)
			}
		}
	}
}
