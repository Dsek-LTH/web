-- A member is either going or interested, never both (see
-- internal/events.Service.SetGoing/SetInterested/ClearAttendance). The
-- database doesn't enforce that; the service always calls a pair of the
-- queries below together instead.

-- name: AddEventGoing :exec
INSERT INTO _event_going ("A", "B")
VALUES (sqlc.arg('event_id'), sqlc.arg('member_id'))
ON CONFLICT ("A", "B") DO NOTHING;

-- name: RemoveEventGoing :exec
DELETE FROM _event_going
WHERE "A" = sqlc.arg('event_id') AND "B" = sqlc.arg('member_id');

-- name: AddEventInterested :exec
INSERT INTO _event_interested ("A", "B")
VALUES (sqlc.arg('event_id'), sqlc.arg('member_id'))
ON CONFLICT ("A", "B") DO NOTHING;

-- name: RemoveEventInterested :exec
DELETE FROM _event_interested
WHERE "A" = sqlc.arg('event_id') AND "B" = sqlc.arg('member_id');

-- name: ListEventGoing :many
SELECT m.id, m.student_id, m.first_name, m.last_name, m.nickname, m.picture_path
FROM _event_going g
JOIN members m ON m.id = g."B"
WHERE g."A" = sqlc.arg('event_id')
ORDER BY m.first_name;

-- name: ListEventInterested :many
SELECT m.id, m.student_id, m.first_name, m.last_name, m.nickname, m.picture_path
FROM _event_interested i
JOIN members m ON m.id = i."B"
WHERE i."A" = sqlc.arg('event_id')
ORDER BY m.first_name;
