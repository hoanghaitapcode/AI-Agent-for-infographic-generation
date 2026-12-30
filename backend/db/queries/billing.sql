-- name: BillingAccount :one
SELECT available, held, spending_locked FROM credit_accounts WHERE owner_id=$1;

-- name: BillingEntries :many
SELECT id, kind, delta_available, delta_held, order_id, job_id, created_at
FROM credit_entries WHERE owner_id=$1 ORDER BY created_at DESC, id DESC LIMIT $2 OFFSET $3;

-- name: BillingHold :execrows
UPDATE credit_accounts SET available=available-$2,held=held+$2,updated_at=clock_timestamp()
WHERE owner_id=$1 AND NOT spending_locked AND $2::bigint>0 AND available >= $2;

-- name: BillingCharge :one
SELECT state,reserved_credits,charged_credits FROM image_usage WHERE job_id=$1;

-- name: BillingCheckDelete :one
SELECT EXISTS (SELECT FROM image_usage u WHERE u.project_id=sqlc.arg(project_id)::uuid
AND (sqlc.narg(artifact_id)::uuid IS NULL OR u.artifact_id=sqlc.narg(artifact_id))
AND u.state IN ('held','awaiting_cost'))
OR EXISTS (SELECT FROM generation_batches b WHERE b.project_id=sqlc.arg(project_id)
AND b.status IN ('running','paused','needs_attention')
AND (sqlc.narg(artifact_id)::uuid IS NULL OR b.artifact_id=sqlc.narg(artifact_id)
OR EXISTS (SELECT FROM generation_batch_pages p WHERE p.batch_id=b.id AND p.output_artifact_id=sqlc.narg(artifact_id)))) AS blocked;
