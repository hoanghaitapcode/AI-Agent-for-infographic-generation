-- name: ListDocumentVersionsByProjectAndOwner :many
SELECT v.document_id, v.revision, v.created_at
FROM document_versions v
JOIN documents d ON d.id = v.document_id
JOIN projects p ON p.id = d.project_id
WHERE d.project_id = $1 AND p.owner_id = $2
ORDER BY v.revision DESC
LIMIT sqlc.arg(page_limit) OFFSET sqlc.arg(page_offset);

-- name: GetDocumentVersionByProjectOwnerAndRevision :one
SELECT v.document_id, v.revision, v.spec, v.created_at
FROM document_versions v
JOIN documents d ON d.id = v.document_id
JOIN projects p ON p.id = d.project_id
WHERE d.project_id = $1
  AND p.owner_id = $2
  AND v.revision = $3;
