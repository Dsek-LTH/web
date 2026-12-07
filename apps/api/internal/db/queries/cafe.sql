-- name: ListMarkdownsByPrefix :many
-- Every markdowns row whose name matches prefix, a LIKE pattern such as
-- "cafe:open%" (the café's opening hours).
SELECT name, markdown_sv, markdown_en
FROM markdowns
WHERE name LIKE sqlc.arg('prefix')
ORDER BY name ASC;

-- name: ListCafeShiftsInRange :many
-- Every shift (with its worker) in [start_date, end_date], both
-- inclusive; callers pass day-aligned bounds. Used for a week's shifts
-- and for one day's (SetShift needs every slot of the day).
SELECT cs.id, cs.date, cs."workerId", cs.time_slot,
       m.id AS worker_member_id, m.student_id AS worker_student_id,
       m.first_name AS worker_first_name, m.last_name AS worker_last_name,
       m.nickname AS worker_nickname, m.picture_path AS worker_picture_path
FROM cafe_shifts cs
JOIN members m ON m.id = cs."workerId"
WHERE cs.date >= sqlc.arg('start_date') AND cs.date <= sqlc.arg('end_date')
ORDER BY cs.date ASC, cs.time_slot ASC;

-- name: GetCafeShiftByID :one
-- A shift with its worker, fetched after CreateCafeShift or
-- UpdateCafeShiftWorker, whose RETURNING can't join the worker.
SELECT cs.id, cs.date, cs."workerId", cs.time_slot,
       m.id AS worker_member_id, m.student_id AS worker_student_id,
       m.first_name AS worker_first_name, m.last_name AS worker_last_name,
       m.nickname AS worker_nickname, m.picture_path AS worker_picture_path
FROM cafe_shifts cs
JOIN members m ON m.id = cs."workerId"
WHERE cs.id = sqlc.arg('id');

-- name: CreateCafeShift :one
INSERT INTO cafe_shifts (date, "workerId", time_slot)
VALUES (sqlc.arg('date'), sqlc.arg('worker_id'), sqlc.arg('time_slot'))
RETURNING id, date, "workerId", time_slot;

-- name: UpdateCafeShiftWorker :one
-- Reassigns an existing shift to a different worker - the admin-only
-- "there's already a shift here, but not this member's" branch.
UPDATE cafe_shifts SET "workerId" = sqlc.arg('worker_id')
WHERE id = sqlc.arg('id')
RETURNING id, date, "workerId", time_slot;

-- name: DeleteCafeShift :execrows
DELETE FROM cafe_shifts WHERE id = sqlc.arg('id');

-- name: GetCiabattaByYearWeek :one
SELECT id, year, week, name FROM ciabatta_of_the_week
WHERE year = sqlc.arg('year') AND week = sqlc.arg('week');

-- name: UpsertCiabatta :one
INSERT INTO ciabatta_of_the_week (year, week, name)
VALUES (sqlc.arg('year'), sqlc.arg('week'), sqlc.arg('name'))
ON CONFLICT (year, week) DO UPDATE SET name = sqlc.arg('name')
RETURNING id, year, week, name;
