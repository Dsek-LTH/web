package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/golang-migrate/migrate/v4"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"

	"github.com/dsek-lth/web/apps/api/internal/db"
)

// TestMigrationsRoundTrip checks every down migration: each one must undo
// its up exactly. One database is migrated up one step at a time from the
// baseline, recording the schema at every version; a second is migrated
// all the way up and then down one step at a time to the baseline (which
// has no down), and must match the first at every version. Then it goes
// up again and must match the newest schema, so an up still runs after
// its down.
//
// Needs Postgres (POSTGRES_URL, from apps/api/.env locally); skips
// without one. The databases are created next to POSTGRES_URL's and
// dropped afterwards.
func TestMigrationsRoundTrip(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	_ = godotenv.Load("../../.env")
	dsn := os.Getenv("POSTGRES_URL")
	if dsn == "" {
		t.Skip("POSTGRES_URL is not set")
	}
	dsn, err := db.NormalizeDSN(dsn)
	if err != nil {
		t.Fatal(err)
	}
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(admin.Close)
	if err := admin.Ping(ctx); err != nil {
		t.Skipf("database unreachable: %v", err)
	}

	ascending := newTestDatabase(ctx, t, admin, dsn)
	descending := newTestDatabase(ctx, t, admin, dsn)

	// Up one step at a time, recording the schema at every version.
	if err := ascending.m.Migrate(baselineVersion); err != nil {
		t.Fatalf("migrate to the baseline: %v", err)
	}
	want := map[uint]string{baselineVersion: ascending.snapshot(ctx, t)}
	var newest uint = baselineVersion
	for {
		err := ascending.m.Steps(1)
		if errors.Is(err, os.ErrNotExist) {
			break // no newer migration
		}
		if err != nil {
			t.Fatalf("up from %d: %v", newest, err)
		}
		newest = ascending.version(t)
		want[newest] = ascending.snapshot(ctx, t)
	}
	if newest == baselineVersion {
		t.Skip("no migrations after the baseline")
	}

	// All the way up, then down one step at a time.
	if err := descending.m.Up(); err != nil {
		t.Fatalf("up: %v", err)
	}
	if got := descending.snapshot(ctx, t); got != want[newest] {
		t.Fatalf(
			"migrating up in one go and step by step differ:\n%s",
			diffLines(want[newest], got),
		)
	}
	for version := newest; version != baselineVersion; {
		if err := descending.m.Steps(-1); err != nil {
			t.Fatalf("down from %d: %v", version, err)
		}
		next := descending.version(t)
		// Fatal: every later step would repeat the same difference.
		if got := descending.snapshot(ctx, t); got != want[next] {
			t.Fatalf(
				"%d's down migration doesn't restore the schema of %d (- expected, + after the down):\n%s",
				version,
				next,
				diffLines(want[next], got),
			)
		}
		version = next
	}

	// And up again.
	if err := descending.m.Up(); err != nil {
		t.Fatalf("up after migrating down: %v", err)
	}
	if got := descending.snapshot(ctx, t); got != want[newest] {
		t.Errorf("migrating up again after the downs differs:\n%s", diffLines(want[newest], got))
	}
}

type testDatabase struct {
	m    *migrate.Migrate
	pool *pgxpool.Pool
}

func newTestDatabase(
	ctx context.Context,
	t *testing.T,
	admin *pgxpool.Pool,
	dsn string,
) *testDatabase {
	t.Helper()
	suffix := make([]byte, 4)
	_, _ = rand.Read(suffix)
	name := "migrate_test_" + hex.EncodeToString(suffix)
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatalf("create test database: %v", err)
	}
	t.Cleanup(func() {
		_, _ = admin.Exec(context.Background(), "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)")
	})

	dsnURL, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	dsnURL.Path = "/" + name
	pool, err := pgxpool.New(ctx, dsnURL.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	migrateDSN, err := defaultSSLMode(dsnURL.String())
	if err != nil {
		t.Fatal(err)
	}
	m, err := migrate.New("file://../../"+migrationsDir, migrateDSN)
	if err != nil {
		t.Fatalf("init migrate: %v", err)
	}
	t.Cleanup(func() { _, _ = m.Close() })
	return &testDatabase{m: m, pool: pool}
}

func (d *testDatabase) version(t *testing.T) uint {
	t.Helper()
	v, dirty, err := d.m.Version()
	if err != nil {
		t.Fatalf("version: %v", err)
	}
	if dirty {
		t.Fatalf("version %d is dirty", v)
	}
	return v
}

// schemaQuery describes the public schema, one line per object: columns
// (with type, nullability, default and generation), constraints, indexes,
// enum types, sequences, views, functions and triggers. golang-migrate's
// schema_migrations is left out. Column order isn't compared: a down that
// re-adds a dropped column puts it last, and queries name their columns.
const schemaQuery = `
WITH tables AS (
    SELECT c.oid, c.relname FROM pg_class c
    JOIN pg_namespace n ON n.oid = c.relnamespace
    WHERE n.nspname = 'public' AND c.relkind IN ('r', 'p')
      AND c.relname <> 'schema_migrations'
)
SELECT line FROM (
    SELECT
        'column ' || t.relname || '.' || a.attname || ' '
            || format_type(a.atttypid, a.atttypmod)
            || CASE WHEN a.attnotnull THEN ' not null' ELSE '' END
            || CASE WHEN a.attgenerated = 's' THEN ' generated as ' ELSE '' END
            || COALESCE(CASE WHEN a.attgenerated = '' THEN ' default ' ELSE '' END
                || pg_get_expr(d.adbin, d.adrelid), '') AS line
    FROM tables t
    JOIN pg_attribute a ON a.attrelid = t.oid AND a.attnum > 0 AND NOT a.attisdropped
    LEFT JOIN pg_attrdef d ON d.adrelid = t.oid AND d.adnum = a.attnum
    UNION ALL
    SELECT         'constraint ' || t.relname || ' ' || co.conname || ' ' || pg_get_constraintdef(co.oid)
    FROM tables t JOIN pg_constraint co ON co.conrelid = t.oid
    UNION ALL
    SELECT 'index ' || indexdef
    FROM pg_indexes WHERE schemaname = 'public' AND tablename <> 'schema_migrations'
    UNION ALL
    SELECT 'enum ' || t.typname || ' ('
        || string_agg(e.enumlabel, ', ' ORDER BY e.enumsortorder) || ')'
    FROM pg_type t
    JOIN pg_namespace n ON n.oid = t.typnamespace
    JOIN pg_enum e ON e.enumtypid = t.oid
    WHERE n.nspname = 'public'
    GROUP BY t.typname
    UNION ALL
    SELECT 'sequence ' || sequencename || ' ' || data_type::text
    FROM pg_sequences WHERE schemaname = 'public'
    UNION ALL
    SELECT 'view ' || viewname || ' ' || definition
    FROM pg_views WHERE schemaname = 'public'
    UNION ALL
    SELECT         'function ' || pg_get_functiondef(p.oid)
    FROM pg_proc p JOIN pg_namespace n ON n.oid = p.pronamespace
    WHERE n.nspname = 'public' AND p.prokind IN ('f', 'p')
    UNION ALL
    SELECT         'trigger ' || pg_get_triggerdef(tg.oid)
    FROM tables t JOIN pg_trigger tg ON tg.tgrelid = t.oid AND NOT tg.tgisinternal
) objects
ORDER BY line COLLATE "C"`

func (d *testDatabase) snapshot(ctx context.Context, t *testing.T) string {
	t.Helper()
	rows, err := d.pool.Query(ctx, schemaQuery)
	if err != nil {
		t.Fatalf("describe schema: %v", err)
	}
	defer rows.Close()
	var builder strings.Builder
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			t.Fatalf("describe schema: %v", err)
		}
		builder.WriteString(line)
		builder.WriteByte('\n')
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("describe schema: %v", err)
	}
	return builder.String()
}

// diffLines lists the lines only in want (-) and only in got (+).
func diffLines(want, got string) string {
	count := func(s string) map[string]int {
		m := map[string]int{}
		for _, l := range strings.Split(strings.TrimSuffix(s, "\n"), "\n") {
			m[l]++
		}
		return m
	}
	wantCounts, gotCounts := count(want), count(got)
	var builder strings.Builder
	for _, l := range strings.Split(strings.TrimSuffix(want, "\n"), "\n") {
		if gotCounts[l] > 0 {
			gotCounts[l]--
			continue
		}
		builder.WriteString("- " + l + "\n")
	}
	for _, l := range strings.Split(strings.TrimSuffix(got, "\n"), "\n") {
		if wantCounts[l] > 0 {
			wantCounts[l]--
			continue
		}
		builder.WriteString("+ " + l + "\n")
	}
	return builder.String()
}
