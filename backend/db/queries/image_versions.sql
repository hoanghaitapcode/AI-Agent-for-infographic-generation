-- name: CheckImageVersionScope :one
SELECT d.id FROM documents d JOIN projects p ON p.id = d.project_id
WHERE d.id = sqlc.arg(document_id) AND d.project_id = sqlc.arg(project_id) AND p.owner_id = sqlc.arg(owner_id);

-- name: ListImageVersions :many
SELECT v.* FROM image_versions v
JOIN documents d ON d.id = v.document_id
JOIN projects p ON p.id = d.project_id
WHERE d.id = sqlc.arg(document_id) AND d.project_id = sqlc.arg(project_id) AND p.owner_id = sqlc.arg(owner_id)
  AND (sqlc.narg(before_number)::integer IS NULL OR v.version_number < sqlc.narg(before_number))
ORDER BY v.version_number DESC
LIMIT sqlc.arg(page_size);

-- name: GetImageVersion :one
SELECT v.* FROM image_versions v
JOIN documents d ON d.id = v.document_id
JOIN projects p ON p.id = d.project_id
WHERE v.id = sqlc.arg(version_id) AND d.id = sqlc.arg(document_id)
  AND d.project_id = sqlc.arg(project_id) AND p.owner_id = sqlc.arg(owner_id);

-- name: GetImageVersionIDByJob :one
SELECT id FROM image_versions WHERE job_id = $1;

-- name: ListPreviousDesigns :many
SELECT v.id, v.asset_id, v.created_at, p.name AS project_name,
       COALESCE(j.request_payload->>'layoutId', '')::text AS layout_id,
       COALESCE(j.request_payload->>'variantId', '')::text AS variant_id,
       COALESCE(j.request_payload->>'styleId', '')::text AS style_id
FROM projects p
JOIN documents d ON d.project_id = p.id
JOIN image_versions v ON v.document_id = d.id
JOIN jobs j ON j.id = v.job_id
JOIN assets a ON a.id = v.asset_id AND a.project_id = p.id
WHERE p.owner_id = sqlc.arg(owner_id)
  AND v.operation = 'generate'
  AND (sqlc.narg(before_at)::timestamptz IS NULL
       OR (v.created_at, v.id) < (sqlc.narg(before_at)::timestamptz, sqlc.narg(before_id)::uuid))
ORDER BY v.created_at DESC, v.id DESC
LIMIT sqlc.arg(page_size);
