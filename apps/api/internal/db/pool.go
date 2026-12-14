package db

import (
	"context"
	"fmt"
	"net/url"

	"github.com/exaring/otelpgx"
	"github.com/jackc/pgx/v5/pgxpool"
)

// NewPool creates a connection pool and verifies it can reach the database.
func NewPool(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	dsn, err := NormalizeDSN(dsn)
	if err != nil {
		return nil, fmt.Errorf("parse dsn: %w", err)
	}

	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("parse dsn: %w", err)
	}
	// A span per query when tracing is on (a no-op otherwise).
	config.ConnConfig.Tracer = otelpgx.NewTracer()
	// pgx prepares each query once per connection, and after five runs
	// Postgres may switch that connection to a generic plan, made without
	// the parameter values. The queries' optional filters
	// (`sqlc.narg('x') IS NULL OR ...`) make a generic plan expect almost
	// no rows, so it picks nested loops without indexes: ListArticles went
	// from 5 ms to over a second on production that way. Planning each run
	// costs a few milliseconds and avoids it.
	config.ConnConfig.RuntimeParams["plan_cache_mode"] = "force_custom_plan"
	// JIT compiling a query pays off for long analytical queries, not for a
	// web app's: when a plan's cost estimate came out high, compiling it
	// took about 0.6 s of a query that runs in milliseconds.
	config.ConnConfig.RuntimeParams["jit"] = "off"
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		return nil, fmt.Errorf("create pool: %w", err)
	}

	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}

	return pool, nil
}

// NormalizeDSN rewrites Prisma-style connection strings for pgx. Prisma
// encodes the target schema as a "schema" query param, which pgx forwards
// verbatim to Postgres as an unknown startup parameter and the server
// rejects; the real GUC for that is "search_path". Exported so cmd/migrate
// (a separate database/sql-based connection, not pgx, but hitting the same
// Postgres) can apply the same rewrite.
func NormalizeDSN(dsn string) (string, error) {
	dsnURL, err := url.Parse(dsn)
	if err != nil {
		return "", err
	}

	q := dsnURL.Query()
	if schema := q.Get("schema"); schema != "" {
		q.Del("schema")
		if q.Get("search_path") == "" {
			q.Set("search_path", schema)
		}
	}
	dsnURL.RawQuery = q.Encode()

	return dsnURL.String(), nil
}
