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

-- name: GetProjectPreview :one
WITH owned_project AS (
    SELECT p.id FROM public.projects p WHERE p.id = sqlc.arg(project_id) AND p.owner_id = sqlc.arg(owner_id)
), designs AS (
    SELECT d.id, d.project_id, d.updated_at, d.spec,
           CASE WHEN jsonb_typeof(d.spec->'elements') = 'array' THEN d.spec->'elements' ELSE '[]'::jsonb END AS elements
    FROM public.documents d JOIN owned_project p ON p.id = d.project_id
)
SELECT COALESCE(
    (
        SELECT jsonb_build_object('kind', 'image', 'assetId', a.id)
        FROM designs d
        CROSS JOIN LATERAL jsonb_array_elements(d.elements) WITH ORDINALITY AS layer(element, position)
        JOIN public.assets a ON a.project_id = d.project_id AND a.id::text = lower(layer.element->>'assetId')
        WHERE layer.element->>'kind' = 'image'
        ORDER BY d.updated_at DESC, d.id, layer.position
        LIMIT 1
    ),
    (
        SELECT jsonb_build_object('kind', 'document', 'spec', d.spec)
        FROM designs d
        WHERE EXISTS (
            SELECT FROM jsonb_array_elements(d.elements) AS layer(element)
            WHERE CASE layer.element->>'kind'
                WHEN 'text' THEN layer.element->>'text' ~ '[^[:space:]]'
                WHEN 'image' THEN nullif(layer.element->>'assetId', '') IS NOT NULL
                ELSE true
            END
        )
        ORDER BY d.updated_at DESC, d.id
        LIMIT 1
    ),
    (
        SELECT jsonb_build_object('kind', 'image', 'assetId', version.asset_id)
        FROM designs d
        JOIN public.image_versions version ON version.document_id = d.id
        ORDER BY d.updated_at DESC, d.id, version.version_number DESC
        LIMIT 1
    ),
    jsonb_build_object('kind', 'empty')
)::jsonb AS preview
FROM owned_project;

-- name: DeleteProjectByIDAndOwner :one
DELETE FROM projects
WHERE id = $1 AND owner_id = $2
RETURNING id;

-- name: TouchProject :exec
UPDATE projects
SET updated_at = statement_timestamp()
WHERE id = $1;

-- name: LockProjectByIDAndOwner :one
SELECT id, owner_id, name, created_at, updated_at
FROM projects
WHERE id = $1 AND owner_id = $2
FOR UPDATE;

-- name: LockProjectByID :one
SELECT id, owner_id, name, created_at, updated_at
FROM projects
WHERE id = $1
FOR UPDATE;
