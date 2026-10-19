-- name: ListDocumentVersionsByProjectAndOwner :many
SELECT v.document_id, v.revision, v.created_at
FROM document_versions v
JOIN documents d ON d.id = v.document_id
JOIN projects p ON p.id = d.project_id
WHERE d.project_id = $1 AND p.owner_id = $2
  AND d.id = (SELECT first_doc.id FROM documents first_doc WHERE first_doc.project_id = d.project_id
              ORDER BY first_doc.created_at ASC, first_doc.id ASC LIMIT 1)
ORDER BY v.revision DESC
LIMIT sqlc.arg(page_limit) OFFSET sqlc.arg(page_offset);

-- name: GetDocumentVersionByProjectOwnerAndRevision :one
SELECT v.document_id, v.revision, v.spec, v.created_at
FROM document_versions v
JOIN documents d ON d.id = v.document_id
JOIN projects p ON p.id = d.project_id
WHERE d.project_id = $1
  AND p.owner_id = $2
  AND d.id = (SELECT first_doc.id FROM documents first_doc WHERE first_doc.project_id = d.project_id
              ORDER BY first_doc.created_at ASC, first_doc.id ASC LIMIT 1)
  AND v.revision = $3;
