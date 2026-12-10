-- name: ListAccessPolicies :many
-- Optional apiName filter; joins member first/last name for studentId-scoped
-- rows (role-scoped rows have no member to join).
SELECT ap.id, ap.api_name, ap.role, ap.student_id, ap.created_at,
       m.first_name AS member_first_name, m.last_name AS member_last_name
FROM api_access_policies ap
LEFT JOIN members m ON m.student_id = ap.student_id
WHERE sqlc.narg('api_name')::text IS NULL OR ap.api_name = sqlc.narg('api_name')::text
ORDER BY ap.api_name, ap.created_at;

-- name: ListAPINameGrantCounts :many
-- Every apiName with at least one grant, and how many, for the admin
-- access page.
SELECT api_name, count(*)::int AS grant_count
FROM api_access_policies
GROUP BY api_name
ORDER BY api_name;

-- name: CountMembersByStudentIDs :one
SELECT count(*) FROM members WHERE student_id = ANY(sqlc.arg(student_ids)::text[]);

-- name: CreateAccessPoliciesBulk :many
-- One statement, so a batch is all-or-nothing.
INSERT INTO api_access_policies (api_name, role, student_id)
SELECT sqlc.arg(api_name)::text, r, NULL FROM unnest(sqlc.arg(roles)::text[]) AS r
UNION ALL
SELECT sqlc.arg(api_name)::text, NULL, s FROM unnest(sqlc.arg(student_ids)::text[]) AS s
RETURNING id, api_name, role, student_id, created_at;

-- name: CreateAccessPolicy :one
INSERT INTO api_access_policies (api_name, role, student_id)
VALUES ($1, $2, $3)
RETURNING id, api_name, role, student_id, created_at;

-- name: DeleteAccessPoliciesByAPIName :exec
-- Every grant of one policy, for when what it's about is deleted.
DELETE FROM api_access_policies WHERE api_name = sqlc.arg('api_name');

-- name: DeleteAccessPolicy :execrows
DELETE FROM api_access_policies WHERE id = $1;

-- name: ListPoliciesForRolesOrStudentID :many
-- A policy applies if it's granted to any of the caller's roles, or to
-- their student_id. Pass a NULL student_id for an anonymous caller:
-- "student_id = NULL" never matches.
SELECT api_name
FROM api_access_policies
WHERE role = ANY(sqlc.arg('roles')::text[])
   OR student_id = sqlc.narg('student_id');
