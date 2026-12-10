-- name: ListMemberMandatesWithPosition :many
-- A member's whole mandate history, with what medals.MemberMedals needs
-- to work out their medal semesters.
SELECT m.start_date, m.end_date, p.board_member, p.committee_id
FROM mandates m
JOIN positions p ON p.id = m.position_id
WHERE m.member_id = $1;

-- name: ListMemberIDsWithMandateActiveDuring :many
-- Members who held a mandate during [start, end): the candidates for a
-- medal that semester.
SELECT DISTINCT member_id
FROM mandates
WHERE start_date < sqlc.arg('window_end')::date AND end_date >= sqlc.arg('window_start')::date;

-- name: ListMandatesForMembersBefore :many
-- Every mandate of the given members that started before the cutoff, not
-- only those in the window; Go works out the semesters they count for.
SELECT mn.member_id, mn.start_date, mn.end_date, p.board_member, p.committee_id
FROM mandates mn
JOIN positions p ON p.id = mn.position_id
WHERE mn.member_id = ANY(sqlc.arg('member_ids')::uuid[])
  AND mn.start_date < sqlc.arg('cutoff')::date;

-- name: ListCommitteesWithMedals :many
-- Committees with a committee medal: all but valb, other, dchip and
-- medalj.
SELECT id, name_sv, name_en
FROM committees
WHERE short_name IS NULL OR short_name NOT IN ('valb', 'other', 'dchip', 'medalj');

-- name: ListMembersByIDs :many
SELECT id, student_id, first_name, last_name
FROM members
WHERE id = ANY($1::uuid[]);
