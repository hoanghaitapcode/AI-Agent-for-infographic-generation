-- name: InsertGenerationBatch :one
INSERT INTO generation_batches (
    id, owner_id, project_id, artifact_id, approved_outline_id, content_hash,
    base_workspace_version, compiler_version, provider_mode, idempotency_key, request_hash,
    billing_source, billing_provider, billing_credential_id, style_id
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)
RETURNING *;

-- name: LockActiveBatchCredential :one
-- Validate metadata in the batch transaction, without loading the secret or
-- borrowing a second pool connection. Serialize admission with revocation.
SELECT id FROM image_credentials
WHERE id = $1 AND owner_id = $2 AND provider = $3 AND revoked_at IS NULL
FOR SHARE;

-- name: GetGenerationBatchByKey :one
SELECT * FROM generation_batches
WHERE owner_id = $1 AND project_id = $2 AND artifact_id = $3 AND idempotency_key = $4;

-- name: GetGenerationBatch :one
SELECT * FROM generation_batches
WHERE owner_id = $1 AND project_id = $2 AND artifact_id = $3 AND id = $4;

-- name: LockGenerationBatch :one
SELECT * FROM generation_batches
WHERE owner_id = $1 AND project_id = $2 AND artifact_id = $3 AND id = $4
FOR UPDATE;

-- name: GetActiveGenerationBatch :one
SELECT id, artifact_id FROM generation_batches
WHERE project_id = $1 AND status IN ('running', 'paused', 'needs_attention');

-- name: ListGenerationBatches :many
SELECT * FROM generation_batches
WHERE owner_id = $1 AND project_id = $2 AND artifact_id = $3
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(page_size);

-- name: SetGenerationBatchStatus :one
UPDATE generation_batches SET status = $2, updated_at = clock_timestamp()
WHERE id = $1
RETURNING *;

-- name: InsertGenerationBatchPage :exec
INSERT INTO generation_batch_pages (
    batch_id, page_index, page_id, title, output_artifact_id, target_id, base_revision, prompt, prompt_hash, layout_id, design_snapshot
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11);

-- name: ListGenerationBatchPages :many
SELECT * FROM generation_batch_pages WHERE batch_id = $1 ORDER BY page_index;

-- name: SaveGenerationBatchPage :exec
UPDATE generation_batch_pages SET
    base_revision = $3, attempt = $4, image_idempotency_key = $5, image_job_id = $6, asset_id = $7,
    state = $8, error = $9, application = $10, applied_revision = $11, apply_idempotency_key = $12,
    updated_at = clock_timestamp()
WHERE batch_id = $1 AND page_id = $2;

-- name: GetGenerationBatchSweepCutoff :one
SELECT statement_timestamp()::timestamptz AS sweep_cutoff;

-- name: ListGenerationBatchWork :many
-- Batches the coordinator must look at: a running batch, any batch with an
-- image request in flight, and active batches waiting on an unknown outcome.
SELECT b.id, b.owner_id, b.project_id, b.artifact_id, b.created_at
FROM generation_batches b
WHERE b.created_at <= sqlc.arg(scan_through)::timestamptz
    AND (
        sqlc.narg(after_created_at)::timestamptz IS NULL
        OR (b.created_at, b.id) > (sqlc.narg(after_created_at)::timestamptz, sqlc.narg(after_id)::uuid)
    )
    AND (
        b.status = 'running'
        OR EXISTS (SELECT 1 FROM generation_batch_pages p
            WHERE p.batch_id = b.id AND p.state IN ('dispatching', 'generating'))
        OR (b.status IN ('paused', 'needs_attention') AND EXISTS (SELECT 1 FROM generation_batch_pages p
            WHERE p.batch_id = b.id AND p.state = 'unknown'))
    )
ORDER BY b.created_at, b.id
LIMIT sqlc.arg(page_size)::integer;
