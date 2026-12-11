package dbutil

import (
	"context"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"

	"github.com/dsek-lth/web/apps/api/internal/db"
)

// testPool connects to the dev database (POSTGRES_URL, falling back to the
// repo's .env); the tests skip without one. Advisory locks touch no
// tables, so nothing needs rolling back.
func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	_ = godotenv.Load("../../.env")
	dsn := os.Getenv("POSTGRES_URL")
	if dsn == "" {
		t.Skip("POSTGRES_URL not set")
	}
	pool, err := db.NewPool(context.Background(), dsn)
	if err != nil {
		t.Skipf("database unreachable: %v", err)
	}
	if err := pool.Ping(context.Background()); err != nil {
		pool.Close()
		t.Skipf("database unreachable: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// A class no real lock uses, so a test never waits on a running API.
const testClass LockClass = 1 << 30

func TestTryLock(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	name := t.Name() + time.Now().String()

	unlock, ok, err := TryLock(ctx, pool, testClass, name)
	if err != nil || !ok {
		t.Fatalf("first TryLock: ok %v, err %v", ok, err)
	}
	if _, ok, err := TryLock(ctx, pool, testClass, name); err != nil || ok {
		t.Fatalf("TryLock while held: ok %v, err %v, want false", ok, err)
	}
	other, ok, err := TryLock(ctx, pool, testClass, name+" other")
	if err != nil || !ok {
		t.Fatalf("TryLock on another name: ok %v, err %v", ok, err)
	}
	other()

	unlock()
	again, ok, err := TryLock(ctx, pool, testClass, name)
	if err != nil || !ok {
		t.Fatalf("TryLock after unlock: ok %v, err %v", ok, err)
	}
	again()
}

func TestWithXactLockRunsOneAtATime(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	name := t.Name() + time.Now().String()

	var counter sync.Mutex
	running, maxRunning := 0, 0
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			err := WithXactLock(ctx, pool, testClass, name, func(pgx.Tx) error {
				counter.Lock()
				running++
				maxRunning = max(maxRunning, running)
				counter.Unlock()
				time.Sleep(50 * time.Millisecond)
				counter.Lock()
				running--
				counter.Unlock()
				return nil
			})
			if err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if maxRunning != 1 {
		t.Errorf("%d ran at once, want 1", maxRunning)
	}
}
