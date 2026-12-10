-- name: ListOpenElections :many
-- Elections that haven't closed yet, soonest-closing first, with the
-- committee's name and icon for the election card.
SELECT
    e.id, e.committee_id, e.markdown_sv, e.markdown_en, e.link, e.created_at, e.expires_at,
    c.name_sv AS committee_name_sv,
    c.name_en AS committee_name_en,
    c.dark_image_url AS committee_dark_image_url,
    c.light_image_url AS committee_light_image_url,
    c.mono_image_url AS committee_mono_image_url
FROM elections e
JOIN committees c ON c.id = e.committee_id
WHERE e.expires_at > now()
ORDER BY e.expires_at ASC;

-- name: GetElectionByID :one
-- An election by id, closed or not (for the edit page).
SELECT
    e.id, e.committee_id, e.markdown_sv, e.markdown_en, e.link, e.created_at, e.expires_at,
    c.name_sv AS committee_name_sv,
    c.name_en AS committee_name_en,
    c.dark_image_url AS committee_dark_image_url,
    c.light_image_url AS committee_light_image_url,
    c.mono_image_url AS committee_mono_image_url
FROM elections e
JOIN committees c ON c.id = e.committee_id
WHERE e.id = sqlc.arg(id);

-- name: CreateElection :one
INSERT INTO elections (committee_id, markdown_sv, markdown_en, link, expires_at)
VALUES (sqlc.arg(committee_id), sqlc.arg(markdown_sv), sqlc.arg(markdown_en), sqlc.arg(link), sqlc.arg(expires_at))
RETURNING id, committee_id, markdown_sv, markdown_en, link, created_at, expires_at;

-- name: UpdateElection :one
UPDATE elections
SET committee_id = sqlc.arg(committee_id),
    markdown_sv  = sqlc.arg(markdown_sv),
    markdown_en  = sqlc.arg(markdown_en),
    link         = sqlc.arg(link),
    expires_at   = sqlc.arg(expires_at)
WHERE id = sqlc.arg(id)
RETURNING id, committee_id, markdown_sv, markdown_en, link, created_at, expires_at;

-- name: DeleteElection :execrows
-- Deletes for good: elections have no removed_at column.
DELETE FROM elections WHERE id = sqlc.arg(id);
