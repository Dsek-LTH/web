package dbutil

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/dsek-lth/web/apps/api/internal/db"
)

// LockClass is the first key of a Postgres advisory lock. Each use has its
// own, so two of them never wait on each other by accident; the second key
// is a hash of a name within the class (a folder, a refresh token).
// Advisory locks are what keep work that must not overlap from
// overlapping when the API runs as several replicas.
type LockClass int32

// The classes in use. Never reuse a number for something else: a replica
// still running the old code would share locks with the new one.
const (
	LockSearchSync     LockClass = 1
	LockDocumentFolder LockClass = 2
	LockSessionRefresh LockClass = 3
)

// beginner is a pool, or a transaction to nest a savepoint in.
type beginner interface {
	Begin(ctx context.Context) (pgx.Tx, error)
}

// WithXactLock runs fn in a transaction that first takes the advisory lock
// on (class, name), so calls with the same class and name run one at a
// time across every replica. The lock is released when the transaction
// ends. fn gets the transaction, and may ignore it when what it guards
// isn't in the database.
func WithXactLock(
	ctx context.Context,
	pool beginner,
	class LockClass,
	name string,
	fn func(tx pgx.Tx) error,
) error {
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		err := db.New(tx).AdvisoryXactLock(ctx, db.AdvisoryXactLockParams{
			Class: int32(class),
			Name:  name,
		})
		if err != nil {
			return fmt.Errorf("dbutil: lock %d %q: %w", class, name, err)
		}
		return fn(tx)
	})
}

// TryLock takes the advisory lock on (class, name) if nobody holds it,
// for work that runs longer than a transaction should. It holds a pool
// connection until unlock is called; if the process dies first, the
// connection closes and Postgres releases the lock. ok is false, with a
// nil unlock, when someone else holds the lock.
func TryLock(
	ctx context.Context,
	pool *pgxpool.Pool,
	class LockClass,
	name string,
) (unlock func(), ok bool, err error) {
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return nil, false, fmt.Errorf("dbutil: lock %d %q: %w", class, name, err)
	}
	queries := db.New(conn)
	locked, err := queries.TryAdvisoryLock(ctx, db.TryAdvisoryLockParams{
		Class: int32(class),
		Name:  name,
	})
	if err != nil || !locked {
		conn.Release()
		if err != nil {
			return nil, false, fmt.Errorf("dbutil: lock %d %q: %w", class, name, err)
		}
		return nil, false, nil
	}
	unlock = func() {
		ctx := context.WithoutCancel(ctx)
		unlocked, err := queries.AdvisoryUnlock(ctx, db.AdvisoryUnlockParams{
			Class: int32(class),
			Name:  name,
		})
		if err != nil || !unlocked {
			// Closing the connection is the other way to release it; a
			// pooled connection still holding it would block the lock
			// for good.
			_ = conn.Conn().Close(ctx)
		}
		conn.Release()
	}
	return unlock, true, nil
}
