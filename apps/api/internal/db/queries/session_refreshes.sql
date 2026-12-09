-- name: GetSessionRefresh :one
-- The session a refresh that spent this token returned, if within the
-- grace period.
SELECT session
FROM session_refreshes
WHERE spent_token_hash = sqlc.arg('spent_token_hash')
  AND refreshed_at > now() - make_interval(secs => sqlc.arg('grace_seconds')::float8);

-- name: SaveSessionRefresh :exec
INSERT INTO session_refreshes (spent_token_hash, session)
VALUES (sqlc.arg('spent_token_hash'), sqlc.arg('session'))
ON CONFLICT (spent_token_hash) DO UPDATE
SET session = EXCLUDED.session, refreshed_at = now();

-- name: DeleteExpiredSessionRefreshes :exec
DELETE FROM session_refreshes
WHERE refreshed_at <= now() - make_interval(secs => sqlc.arg('grace_seconds')::float8);
