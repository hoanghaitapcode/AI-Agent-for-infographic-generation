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
