-- name: CreateProject :one
INSERT INTO projects (owner_id, name)
VALUES ($1, $2)
RETURNING id, owner_id, name, created_at, updated_at;

-- name: GetProjectByIDAndOwner :one
SELECT id, owner_id, name, created_at, updated_at
FROM projects
WHERE id = $1 AND owner_id = $2;

-- name: ListProjectsByOwner :many
SELECT id, owner_id, name, created_at, updated_at
FROM projects
WHERE owner_id = $1
ORDER BY updated_at DESC, id
LIMIT sqlc.arg(page_limit) OFFSET sqlc.arg(page_offset);

-- name: DeleteProjectByIDAndOwner :one
DELETE FROM projects
WHERE id = $1 AND owner_id = $2
RETURNING id;

-- name: TouchProject :exec
UPDATE projects
SET updated_at = now()
WHERE id = $1;
