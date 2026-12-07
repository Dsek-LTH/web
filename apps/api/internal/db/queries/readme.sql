-- name: GetReadmeIssue :one
-- (year, number) isn't unique in the table, so this takes the first match,
-- in a fixed order.
SELECT id, title, url, year, number, published_at
FROM readme
WHERE year = sqlc.arg('year') AND number = sqlc.arg('number')
ORDER BY created_at
LIMIT 1;
