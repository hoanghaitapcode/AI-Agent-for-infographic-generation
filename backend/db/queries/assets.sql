-- name: CreateAsset :one
INSERT INTO assets (
    id, project_id, storage_bucket, storage_path, mime_type, size_bytes, content_hash, source, prompt
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9
)
RETURNING id, project_id, storage_bucket, storage_path, mime_type, size_bytes, content_hash, source, prompt, created_at;

-- name: GetAssetByIDAndOwner :one
SELECT a.id, a.project_id, a.storage_bucket, a.storage_path, a.mime_type, a.size_bytes, a.content_hash, a.source, a.prompt, a.created_at
FROM assets a
JOIN projects p ON a.project_id = p.id
WHERE a.id = $1 AND p.owner_id = $2;

-- name: GetAssetByID :one
SELECT id, project_id, storage_bucket, storage_path, mime_type, size_bytes, content_hash, source, prompt, created_at
FROM assets
WHERE id = $1;

-- name: GetAssetByProjectAndHash :one
SELECT id, project_id, storage_bucket, storage_path, mime_type, size_bytes, content_hash, source, prompt, created_at
FROM assets
WHERE project_id = $1 AND content_hash = $2
ORDER BY created_at ASC, id ASC
LIMIT 1;
