-- name: ListGoverningDocuments :many
SELECT id, title, url, type, created_at, updated_at, deleted_at
FROM documents
WHERE deleted_at IS NULL
ORDER BY title ASC;

-- name: GetGoverningDocumentByID :one
-- Only policies and guidelines: the other types can't be created or
-- edited.
SELECT id, title, url, type, created_at, updated_at, deleted_at
FROM documents
WHERE id = $1 AND deleted_at IS NULL AND type IN ('POLICY', 'GUIDELINE');

-- name: GetAnyGoverningDocumentByID :one
-- Any type, unlike GetGoverningDocumentByID: the list page can delete any
-- document.
SELECT id, title, url, type, created_at, updated_at, deleted_at
FROM documents
WHERE id = $1 AND deleted_at IS NULL;

-- name: CreateGoverningDocument :one
INSERT INTO documents (title, url, type)
VALUES ($1, $2, $3)
RETURNING id, title, url, type, created_at, updated_at, deleted_at;

-- name: UpdateGoverningDocument :one
UPDATE documents
SET title = $2, url = $3, type = $4, updated_at = now()
WHERE id = $1
RETURNING id, title, url, type, created_at, updated_at, deleted_at;

-- name: SoftDeleteGoverningDocument :exec
UPDATE documents SET deleted_at = now() WHERE id = $1;
