-- name: CreateDocument :one
INSERT INTO documents (id, project_id, revision, spec)
VALUES ($1, $2, 1, $3)
RETURNING id, project_id, revision, spec, created_at, updated_at;

-- name: GetDocumentByProjectAndOwner :one
SELECT d.id, d.project_id, d.revision, d.spec, d.created_at, d.updated_at
FROM documents d
JOIN projects p ON p.id = d.project_id
WHERE d.project_id = $1 AND p.owner_id = $2
ORDER BY d.created_at ASC, d.id ASC
LIMIT 1;

-- name: UpdateDocumentIfRevision :one
UPDATE documents AS d
SET revision = d.revision + 1,
    spec = sqlc.arg(spec),
    updated_at = statement_timestamp()
FROM projects AS p
WHERE d.project_id = sqlc.arg(project_id)
  AND p.id = d.project_id
  AND d.id = (SELECT first_doc.id FROM documents first_doc
              WHERE first_doc.project_id = d.project_id ORDER BY first_doc.created_at ASC, first_doc.id ASC LIMIT 1)
  AND p.owner_id = sqlc.arg(owner_id)
  AND d.revision = sqlc.arg(base_revision)
RETURNING d.id, d.project_id, d.revision, d.spec, d.created_at, d.updated_at;

-- name: CreateDocumentVersion :one
INSERT INTO document_versions (document_id, revision, spec)
VALUES ($1, $2, $3)
RETURNING document_id, revision, spec, created_at;

-- name: LockDocumentByProject :one
SELECT id, project_id, revision, spec, created_at, updated_at
FROM documents
WHERE project_id = $1
ORDER BY created_at ASC, id ASC
LIMIT 1
FOR UPDATE;

-- name: GetAssetsForDocument :many
SELECT id
FROM assets
WHERE id = ANY(sqlc.arg(asset_ids)::uuid[]) AND project_id = sqlc.arg(project_id)
FOR KEY SHARE;

-- name: LockDocumentByID :one
SELECT id, project_id, revision, spec, created_at, updated_at
FROM documents
WHERE id = $1 AND project_id = $2
FOR UPDATE;

