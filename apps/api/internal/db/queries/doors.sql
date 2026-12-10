-- name: ListDoors :many
SELECT name, id, verbose_name FROM doors ORDER BY verbose_name;

-- name: GetDoorByName :one
SELECT name, id, verbose_name FROM doors WHERE name = $1;

-- name: ListDoorAccessPoliciesForAdmin :many
-- The admin edit-door page's list: every policy for a door that hasn't
-- ended (including ones that haven't started), with the member it names
-- if any.
SELECT dap.id, dap.door_name, dap.role, dap.student_id, dap.start_datetime,
       dap.end_datetime, dap.is_ban, dap.information,
       m.id AS member_id, m.first_name AS member_first_name,
       m.last_name AS member_last_name, m.nickname AS member_nickname
FROM door_access_policies dap
LEFT JOIN members m ON m.student_id = dap.student_id
WHERE dap.door_name = sqlc.arg('door_name')
  AND (dap.end_datetime >= now() OR dap.end_datetime IS NULL)
ORDER BY dap.start_datetime ASC, dap.role ASC, dap.student_id ASC;

-- name: ListActiveDoorAccessPoliciesForSalto :many
-- The policies in effect right now (started and not ended), which
-- GET /salto/{door} resolves into the students allowed through.
SELECT role, student_id, is_ban
FROM door_access_policies
WHERE door_name = sqlc.arg('door_name')
  AND (start_datetime <= now() OR start_datetime IS NULL)
  AND (end_datetime >= now() OR end_datetime IS NULL);

-- name: CreateDoorAccessPolicy :one
INSERT INTO door_access_policies (door_name, role, student_id, start_datetime, end_datetime, is_ban, information)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING id, door_name, role, student_id, start_datetime, end_datetime, is_ban, information;

-- name: DeleteDoorAccessPolicy :execrows
DELETE FROM door_access_policies
WHERE id = sqlc.arg('id') AND door_name = sqlc.arg('door_name');

-- name: ExistsPositionWithPrefix :one
-- pattern is built by the caller as "{prefix}%", with prefix's own LIKE
-- wildcards escaped (dbutil.EscapeLike), so this is a literal prefix match.
SELECT EXISTS(SELECT 1 FROM positions WHERE id LIKE sqlc.arg('pattern')::text) AS exists;

-- name: ListPositionIDsMatchingPrefixes :many
-- patterns are caller-built "{role}%" LIKE patterns, one per non-wildcard
-- role a door policy names, escaped as in ExistsPositionWithPrefix. The
-- exception is the role "_" (signed in), which the caller passes as "%" so
-- it matches every position.
SELECT id FROM positions WHERE id LIKE ANY(sqlc.arg('patterns')::text[]);

-- name: ListStudentIDsForActivePositions :many
-- Holders of a mandate that hasn't ended (current or electus) for any of
-- the given positions - the role-based half of salto's allowed-student
-- list.
SELECT DISTINCT m.student_id
FROM mandates ma
JOIN members m ON m.id = ma.member_id
WHERE ma.position_id = ANY(sqlc.arg('position_ids')::text[])
  AND ma.end_date >= CURRENT_DATE
  AND m.student_id IS NOT NULL;

-- name: ListRecentMemberStudentIDs :many
-- The members a door policy for the "*" role lets in: every member whose
-- class year is within the last ten years.
SELECT student_id FROM members
WHERE class_year >= sqlc.arg('min_class_year')::int AND student_id IS NOT NULL;

-- name: ListActivePositionsForMemberByStudentID :many
-- For the "your door access" list on a member's own profile: the
-- positions they hold a mandate for that hasn't ended (current or
-- electus, as for Salto). Their ids give the roles to look up, and their
-- names are shown instead of the raw roles.
SELECT DISTINCT p.id, p.name_sv, p.name_en, p.board_member
FROM positions p
JOIN mandates ma ON ma.position_id = p.id
JOIN members m ON m.id = ma.member_id
WHERE m.student_id = sqlc.arg('student_id')
  AND ma.end_date >= CURRENT_DATE;

-- name: ListDoorAccessPoliciesForMemberView :many
-- The door policies on a member's own profile: those that aren't bans and
-- name the member's student id or one of roles (computed in Go: every
-- dot-prefix of each position they hold, plus "*", "_" and "dsek.styr" as
-- they apply). The roles are matched exactly; Salto instead matches a
-- stored role as a prefix of position ids.
SELECT dap.door_name, dor.verbose_name, dap.role, dap.student_id,
       dap.start_datetime, dap.end_datetime
FROM door_access_policies dap
JOIN doors dor ON dor.name = dap.door_name
WHERE dap.is_ban = false
  AND (dap.start_datetime <= now() OR dap.start_datetime IS NULL)
  AND (dap.end_datetime >= now() OR dap.end_datetime IS NULL)
  AND (
    dap.student_id = sqlc.arg('student_id')
    OR dap.role = ANY(sqlc.arg('roles')::text[])
  );
