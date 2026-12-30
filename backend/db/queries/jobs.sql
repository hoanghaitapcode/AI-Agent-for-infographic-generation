-- name: CreateJob :one
INSERT INTO jobs (
    id, project_id, document_id, kind, status, idempotency_key, request_payload, provider, provider_job_id, target_id, base_revision, request_fingerprint, execution_phase, provider_request_key
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14
)
RETURNING id, project_id, document_id, kind, status, idempotency_key, request_payload, provider, provider_job_id, target_id, base_revision, result_asset_id, error_message, created_at, updated_at, request_fingerprint, execution_phase, provider_request_key, lease_token, lease_expires_at, dispatched_at, staged_result_ref, error_code;

-- name: GetJobByID :one
SELECT id, project_id, document_id, kind, status, idempotency_key, request_payload, provider, provider_job_id, target_id, base_revision, result_asset_id, error_message, created_at, updated_at, request_fingerprint, execution_phase, provider_request_key, lease_token, lease_expires_at, dispatched_at, staged_result_ref, error_code
FROM jobs
WHERE id = $1;

-- name: GetJobByIDAndOwner :one
SELECT j.id, j.project_id, j.document_id, j.kind, j.status, j.idempotency_key, j.request_payload, j.provider, j.provider_job_id, j.target_id, j.base_revision, j.result_asset_id, j.error_message, j.created_at, j.updated_at, j.request_fingerprint, j.execution_phase, j.provider_request_key, j.lease_token, j.lease_expires_at, j.dispatched_at, j.staged_result_ref, j.error_code
FROM jobs j
JOIN projects p ON j.project_id = p.id
WHERE j.id = $1 AND p.owner_id = $2;

-- name: GetJobByIdempotencyKey :one
SELECT id, project_id, document_id, kind, status, idempotency_key, request_payload, provider, provider_job_id, target_id, base_revision, result_asset_id, error_message, created_at, updated_at, request_fingerprint, execution_phase, provider_request_key, lease_token, lease_expires_at, dispatched_at, staged_result_ref, error_code
FROM jobs
WHERE project_id = $1 AND idempotency_key = $2;

-- name: UpdateJobStatus :one
UPDATE jobs
SET status = $2, provider_job_id = COALESCE($3, provider_job_id), result_asset_id = COALESCE($4, result_asset_id), error_message = COALESCE($5, error_message), execution_phase = CASE WHEN $2 = 'succeeded' THEN 'completed' WHEN $2 IN ('failed', 'cancelled') THEN 'failed' ELSE execution_phase END, updated_at = statement_timestamp()
WHERE id = $1
  AND (status IN ('queued', 'running') OR (status = 'succeeded' AND $2 = 'succeeded' AND result_asset_id = $4))
RETURNING id, project_id, document_id, kind, status, idempotency_key, request_payload, provider, provider_job_id, target_id, base_revision, result_asset_id, error_message, created_at, updated_at, request_fingerprint, execution_phase, provider_request_key, lease_token, lease_expires_at, dispatched_at, staged_result_ref, error_code;

-- name: ClaimJobDispatch :one
UPDATE jobs
SET execution_phase = 'dispatching', updated_at = statement_timestamp()
WHERE id = $1 AND execution_phase = $2
RETURNING id, project_id, document_id, kind, status, idempotency_key, request_payload, provider, provider_job_id, target_id, base_revision, result_asset_id, error_message, created_at, updated_at, request_fingerprint, execution_phase, provider_request_key, lease_token, lease_expires_at, dispatched_at, staged_result_ref, error_code;

-- name: UpdateJobAfterSubmit :one
UPDATE jobs
SET status = $2, provider_job_id = COALESCE($3, provider_job_id), execution_phase = $4, error_message = COALESCE($5, error_message), updated_at = statement_timestamp()
WHERE id = $1
RETURNING id, project_id, document_id, kind, status, idempotency_key, request_payload, provider, provider_job_id, target_id, base_revision, result_asset_id, error_message, created_at, updated_at, request_fingerprint, execution_phase, provider_request_key, lease_token, lease_expires_at, dispatched_at, staged_result_ref, error_code;

-- name: GetNextQueuedJob :one
SELECT id, project_id, document_id, kind, status, idempotency_key, request_payload, provider, provider_job_id, target_id, base_revision, result_asset_id, error_message, created_at, updated_at, request_fingerprint, execution_phase, provider_request_key, lease_token, lease_expires_at, dispatched_at, staged_result_ref, error_code
FROM jobs
WHERE status = 'queued'
ORDER BY created_at ASC
FOR UPDATE SKIP LOCKED
LIMIT 1;

-- name: ClaimJobForWorker :one
WITH candidate AS (
    SELECT id
    FROM jobs
    WHERE status NOT IN ('succeeded', 'failed', 'cancelled')
      AND (
          (execution_phase IN ('reserved','edit_polling') AND (lease_token IS NULL OR lease_expires_at IS NULL OR lease_expires_at < statement_timestamp()
              OR (lease_token = 'references:pending' AND request_payload->>'referenceSourceAssetId' IS NOT NULL)))
          OR (execution_phase = 'finalizing' AND staged_result_ref IS NOT NULL AND (lease_token IS NULL OR lease_expires_at IS NULL OR lease_expires_at < statement_timestamp()))
      )
    ORDER BY created_at ASC
    FOR UPDATE SKIP LOCKED
    LIMIT 1
)
UPDATE jobs j
SET lease_token = $1,
    lease_expires_at = statement_timestamp() + ($2 || ' seconds')::interval,
    updated_at = statement_timestamp()
FROM candidate
WHERE j.id = candidate.id
RETURNING j.id, j.project_id, j.document_id, j.kind, j.status, j.idempotency_key, j.request_payload, j.provider, j.provider_job_id, j.target_id, j.base_revision, j.result_asset_id, j.error_message, j.created_at, j.updated_at, j.request_fingerprint, j.execution_phase, j.provider_request_key, j.lease_token, j.lease_expires_at, j.dispatched_at, j.staged_result_ref, j.error_code;

-- name: RenewJobLease :one
UPDATE jobs
SET lease_expires_at = statement_timestamp() + ($3 || ' seconds')::interval,
    updated_at = statement_timestamp()
WHERE id = $1 AND lease_token = $2 AND (lease_expires_at IS NULL OR lease_expires_at > statement_timestamp())
RETURNING id, lease_token, lease_expires_at;

-- name: TransitionJobToDispatching :one
UPDATE jobs
SET execution_phase = 'dispatching',
    status = 'running',
    dispatched_at = statement_timestamp(),
    updated_at = statement_timestamp()
WHERE id = $1 AND lease_token = $2 AND execution_phase = 'reserved' AND (lease_expires_at IS NULL OR lease_expires_at > statement_timestamp())
RETURNING id, project_id, document_id, kind, status, idempotency_key, request_payload, provider, provider_job_id, target_id, base_revision, result_asset_id, error_message, created_at, updated_at, request_fingerprint, execution_phase, provider_request_key, lease_token, lease_expires_at, dispatched_at, staged_result_ref, error_code;

-- name: StageJobResult :one
UPDATE jobs
SET execution_phase = 'finalizing',
    staged_result_ref = $3,
    provider_job_id = COALESCE($4, provider_job_id),
    updated_at = statement_timestamp()
WHERE id = $1 AND lease_token = $2 AND (lease_expires_at IS NULL OR lease_expires_at > statement_timestamp())
RETURNING id, project_id, document_id, kind, status, idempotency_key, request_payload, provider, provider_job_id, target_id, base_revision, result_asset_id, error_message, created_at, updated_at, request_fingerprint, execution_phase, provider_request_key, lease_token, lease_expires_at, dispatched_at, staged_result_ref, error_code;

-- name: FinalizeJobSuccess :one
UPDATE jobs
SET status = 'succeeded',
    execution_phase = 'completed',
    result_asset_id = $3,
    error_message = NULL,
    error_code = NULL,
    updated_at = statement_timestamp()
WHERE id = $1 AND lease_token = $2 AND (lease_expires_at IS NULL OR lease_expires_at > statement_timestamp())
  AND (status IN ('queued', 'running') OR (status = 'succeeded' AND result_asset_id = $3))
RETURNING id, project_id, document_id, kind, status, idempotency_key, request_payload, provider, provider_job_id, target_id, base_revision, result_asset_id, error_message, created_at, updated_at, request_fingerprint, execution_phase, provider_request_key, lease_token, lease_expires_at, dispatched_at, staged_result_ref, error_code;

-- name: FinalizeJobFailure :one
UPDATE jobs
SET status = 'failed',
    execution_phase = 'failed',
    error_code = $3,
    error_message = $4,
    updated_at = statement_timestamp()
WHERE id = $1 AND lease_token = $2 AND (lease_expires_at IS NULL OR lease_expires_at > statement_timestamp())
  AND status IN ('queued', 'running')
RETURNING id, project_id, document_id, kind, status, idempotency_key, request_payload, provider, provider_job_id, target_id, base_revision, result_asset_id, error_message, created_at, updated_at, request_fingerprint, execution_phase, provider_request_key, lease_token, lease_expires_at, dispatched_at, staged_result_ref, error_code;

-- name: ReconcileExpiredDispatchingJobs :many
UPDATE jobs
SET status = 'failed',
    execution_phase = 'unknown',
    error_code = 'provider_outcome_unknown',
    error_message = 'Provider outcome uncertain after lease expiry or restart; manual review required.',
    updated_at = statement_timestamp()
WHERE execution_phase = 'dispatching'
  AND staged_result_ref IS NULL
  AND (lease_expires_at IS NOT NULL AND lease_expires_at < statement_timestamp())
  AND status NOT IN ('succeeded', 'failed', 'cancelled')
RETURNING id, project_id, idempotency_key, execution_phase, error_code;

-- name: ReconcileLegacyOrphanedJobs :many
UPDATE jobs
SET status = 'failed',
    execution_phase = 'unknown',
    error_code = 'provider_outcome_unknown',
    error_message = 'Legacy job without durable evidence marked unknown after reconcile.',
    updated_at = statement_timestamp()
WHERE (execution_phase = 'legacy_unknown' OR (status IN ('queued', 'running') AND execution_phase IS NULL))
  AND status NOT IN ('succeeded', 'failed', 'cancelled')
  AND created_at < statement_timestamp() - INTERVAL '5 minutes'
RETURNING id, project_id, idempotency_key, execution_phase, error_code;

-- name: GetDocumentIDByProject :one
SELECT id FROM documents WHERE project_id = $1 ORDER BY created_at ASC, id ASC LIMIT 1;
