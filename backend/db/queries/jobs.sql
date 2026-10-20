-- name: CreateJob :one
INSERT INTO jobs (
    id, project_id, document_id, kind, status, idempotency_key, request_payload, provider, provider_job_id, target_id, base_revision
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11
)
RETURNING id, project_id, document_id, kind, status, idempotency_key, request_payload, provider, provider_job_id, target_id, base_revision, result_asset_id, error_message, created_at, updated_at;

-- name: GetJobByID :one
SELECT id, project_id, document_id, kind, status, idempotency_key, request_payload, provider, provider_job_id, target_id, base_revision, result_asset_id, error_message, created_at, updated_at
FROM jobs
WHERE id = $1;

-- name: GetJobByIDAndOwner :one
SELECT j.id, j.project_id, j.document_id, j.kind, j.status, j.idempotency_key, j.request_payload, j.provider, j.provider_job_id, j.target_id, j.base_revision, j.result_asset_id, j.error_message, j.created_at, j.updated_at
FROM jobs j
JOIN projects p ON j.project_id = p.id
WHERE j.id = $1 AND p.owner_id = $2;

-- name: GetJobByIdempotencyKey :one
SELECT id, project_id, document_id, kind, status, idempotency_key, request_payload, provider, provider_job_id, target_id, base_revision, result_asset_id, error_message, created_at, updated_at
FROM jobs
WHERE project_id = $1 AND idempotency_key = $2;

-- name: UpdateJobStatus :one
UPDATE jobs
SET status = $2, provider_job_id = COALESCE($3, provider_job_id), result_asset_id = COALESCE($4, result_asset_id), error_message = COALESCE($5, error_message), updated_at = statement_timestamp()
WHERE id = $1
RETURNING id, project_id, document_id, kind, status, idempotency_key, request_payload, provider, provider_job_id, target_id, base_revision, result_asset_id, error_message, created_at, updated_at;

-- name: GetNextQueuedJob :one
SELECT id, project_id, document_id, kind, status, idempotency_key, request_payload, provider, provider_job_id, target_id, base_revision, result_asset_id, error_message, created_at, updated_at
FROM jobs
WHERE status = 'queued'
ORDER BY created_at ASC
FOR UPDATE SKIP LOCKED
LIMIT 1;

-- name: GetDocumentIDByProject :one
SELECT id FROM documents WHERE project_id = $1 ORDER BY created_at ASC, id ASC LIMIT 1;

-- name: RecoverStaleJobs :execrows
UPDATE jobs
SET status = 'failed',
    error_message = @error_message,
    updated_at = statement_timestamp()
WHERE status IN ('queued', 'running')
  AND updated_at < @stale_before;

