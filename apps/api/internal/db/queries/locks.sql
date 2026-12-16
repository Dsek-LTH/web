-- Advisory locks (internal/dbutil/locks.go). Each takes a class, which
-- keeps the users apart, and a name hashed into the second key.

-- name: TryAdvisoryLock :one
SELECT pg_try_advisory_lock(sqlc.arg('class')::int, hashtext(sqlc.arg('name')::text));

-- name: AdvisoryUnlock :one
SELECT pg_advisory_unlock(sqlc.arg('class')::int, hashtext(sqlc.arg('name')::text));

-- name: AdvisoryXactLock :exec
SELECT pg_advisory_xact_lock(sqlc.arg('class')::int, hashtext(sqlc.arg('name')::text));
