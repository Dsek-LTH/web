-- name: ListTags :many
SELECT id, name_sv, name_en, color, is_default FROM tags ORDER BY name_sv;

-- name: ListTagUseCounts :many
-- How many articles and events have each tag; deleting a tag takes it off
-- all of them.
SELECT t.id,
       (SELECT count(*) FROM _article_tags a WHERE a."B" = t.id) AS article_count,
       (SELECT count(*) FROM _event_tags e WHERE e."B" = t.id) AS event_count
FROM tags t;

-- name: DeleteTag :execrows
-- Its links to articles, events and subscriptions go with it (ON DELETE
-- CASCADE).
DELETE FROM tags WHERE id = sqlc.arg('id');

-- name: ListTagsForArticles :many
SELECT t."A" AS article_id, tags.id, tags.name_sv, tags.name_en, tags.color, tags.is_default
FROM _article_tags t
JOIN tags ON tags.id = t."B"
WHERE t."A" = ANY($1::uuid[])
ORDER BY tags.name_sv;

-- name: ClearArticleTags :exec
DELETE FROM _article_tags WHERE "A" = sqlc.arg('article_id');

-- name: AddArticleTags :exec
INSERT INTO _article_tags ("A", "B")
SELECT sqlc.arg('article_id'), unnest(sqlc.arg('tag_ids')::uuid[])
ON CONFLICT ("A", "B") DO NOTHING;

-- name: CreateTag :one
INSERT INTO tags (name_sv) VALUES ($1)
RETURNING id, name_sv, name_en, color, is_default;

-- name: UpdateTag :one
-- Full-replace of the editable fields (the tag admin dialog always sends
-- all three).
UPDATE tags SET name_sv = $2, name_en = $3, color = $4
WHERE id = $1
RETURNING id, name_sv, name_en, color, is_default;
