-- name: GetInfoPage :one
-- A page by its slug, or by one of its aliases when no page has that slug.
SELECT id, slug, aliases, title_sv, title_en, created_at, updated_at, updated_by, version
FROM info_pages
WHERE slug = sqlc.arg(slug) OR sqlc.arg(slug) = ANY(aliases)
ORDER BY slug = sqlc.arg(slug) DESC
LIMIT 1;

-- name: ListInfoSections :many
SELECT id, page_id, position, style, heading_sv, heading_en, body_sv, body_en,
       image, image_alt_sv, image_alt_en
FROM info_sections
WHERE page_id = sqlc.arg(page_id)
ORDER BY position;

-- name: InfoSlugsTaken :one
-- Whether any page other than except_id uses one of slugs as its slug or
-- an alias.
SELECT EXISTS (
    SELECT 1 FROM info_pages
    WHERE (sqlc.narg(except_id)::uuid IS NULL OR id != sqlc.narg(except_id)::uuid)
      AND (slug = ANY(sqlc.arg(slugs)::text[]) OR aliases && sqlc.arg(slugs)::text[])
)::bool;

-- name: CreateInfoPage :one
INSERT INTO info_pages (slug, title_sv, title_en, updated_by)
VALUES (sqlc.arg(slug), sqlc.arg(title_sv), sqlc.narg(title_en), sqlc.narg(updated_by))
RETURNING id;

-- name: UpdateInfoPageIfVersion :execrows
-- Saves the page's own fields and bumps its version, only if it is still
-- at version: the check and the update are one step, so of two saves from
-- the same version only one gets through.
UPDATE info_pages
SET title_sv   = sqlc.arg(title_sv),
    title_en   = sqlc.narg(title_en),
    aliases    = sqlc.arg(aliases)::text[],
    updated_by = sqlc.narg(updated_by),
    updated_at = CURRENT_TIMESTAMP,
    version    = version + 1
WHERE id = sqlc.arg(id) AND version = sqlc.arg(version);

-- name: DeleteInfoSectionsExcept :exec
DELETE FROM info_sections
WHERE page_id = sqlc.arg(page_id) AND NOT (id = ANY(sqlc.arg(keep_ids)::uuid[]));

-- name: UpsertInfoSection :execrows
-- Creates the section or updates it in place. A section of another page
-- is left alone (0 rows), so an id can't be used to overwrite it.
INSERT INTO info_sections (
    id, page_id, position, style, heading_sv, heading_en, body_sv, body_en,
    image, image_alt_sv, image_alt_en
) VALUES (
    sqlc.arg(id), sqlc.arg(page_id), sqlc.arg(position), sqlc.arg(style),
    sqlc.narg(heading_sv), sqlc.narg(heading_en), sqlc.narg(body_sv), sqlc.narg(body_en),
    sqlc.narg(image), sqlc.narg(image_alt_sv), sqlc.narg(image_alt_en)
)
ON CONFLICT (id) DO UPDATE
SET position     = EXCLUDED.position,
    style        = EXCLUDED.style,
    heading_sv   = EXCLUDED.heading_sv,
    heading_en   = EXCLUDED.heading_en,
    body_sv      = EXCLUDED.body_sv,
    body_en      = EXCLUDED.body_en,
    image        = EXCLUDED.image,
    image_alt_sv = EXCLUDED.image_alt_sv,
    image_alt_en = EXCLUDED.image_alt_en
WHERE info_sections.page_id = EXCLUDED.page_id;

-- name: DeleteInfoPage :exec
DELETE FROM info_pages WHERE id = sqlc.arg(id);
