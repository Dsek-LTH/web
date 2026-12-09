package tickets

import (
	"context"
	"os"
	"testing"

	"github.com/joho/godotenv"

	"github.com/dsek-lth/web/apps/api/internal/db"
)

// The sweep runs a lottery whose timer was lost (its replica stopped), and
// leaves one that isn't due alone. Runs against the dev database
// (POSTGRES_URL, falling back to the repo's .env); skipped without one.
func TestSweepRunsDueLotteries(t *testing.T) {
	_ = godotenv.Load("../../.env")
	dsn := os.Getenv("POSTGRES_URL")
	if dsn == "" {
		t.Skip("POSTGRES_URL not set")
	}
	ctx := context.Background()
	pool, err := db.NewPool(ctx, dsn)
	if err != nil {
		t.Skipf("database unreachable: %v", err)
	}
	t.Cleanup(pool.Close)
	if err := pool.Ping(ctx); err != nil {
		t.Skipf("database unreachable: %v", err)
	}

	insert := func(opensIn string) string {
		t.Helper()
		var id string
		err := pool.QueryRow(ctx, `
			INSERT INTO ticket_release
				(event_id, title, quantity, opens_at, grace_window_seconds, closes_at, expires_at, created_by)
			SELECT id, 'sweep test', 1, now() + $1::interval, 60,
				now() + interval '1 day', now() + interval '2 days', 'test'
			FROM events LIMIT 1
			RETURNING id::text`, opensIn).Scan(&id)
		if err != nil {
			t.Fatalf("insert release (needs a seeded event): %v", err)
		}
		t.Cleanup(func() {
			_, _ = pool.Exec(context.Background(), "DELETE FROM ticket_release WHERE id = $1", id)
		})
		return id
	}
	// Opened two minutes ago with a minute's grace: its lottery is due.
	due := insert("-2 minutes")
	later := insert("1 hour")

	NewScheduler(NewService(pool)).sweepOnce(ctx)

	for _, tc := range []struct {
		id, want string
	}{
		{due, ReleaseStatusLotteryDone},
		{later, ReleaseStatusScheduled},
	} {
		var status string
		if err := pool.QueryRow(ctx, "SELECT status FROM ticket_release WHERE id = $1", tc.id).
			Scan(&status); err != nil {
			t.Fatal(err)
		}
		if status != tc.want {
			t.Errorf("release %s: status %q, want %q", tc.id, status, tc.want)
		}
	}
}
