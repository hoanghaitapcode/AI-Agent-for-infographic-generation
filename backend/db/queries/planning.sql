-- name: CheckPlanningArtifact :one
SELECT p.id FROM projects p JOIN documents d ON d.project_id = p.id
WHERE p.owner_id = $1 AND p.id = $2 AND d.id = $3;

-- name: LockPlanningArtifact :one
SELECT p.id FROM projects p JOIN documents d ON d.project_id = p.id
WHERE p.owner_id = $1 AND p.id = $2 AND d.id = $3 FOR UPDATE OF p;

-- name: LockPlanningAdmission :exec
SELECT pg_advisory_xact_lock(hashtextextended('infocraft/planning:' || sqlc.arg(owner_id)::uuid::text, 0));

-- name: GetPlanningMutation :one
SELECT request_hash, response FROM planning_mutations
WHERE owner_id = $1 AND project_id = $2 AND artifact_id = $3 AND operation = $4 AND idempotency_key = $5;

-- name: InsertPlanningMutation :exec
INSERT INTO planning_mutations (owner_id, project_id, artifact_id, operation, idempotency_key, request_hash, response)
VALUES ($1, $2, $3, $4, $5, $6, $7);

-- name: GetPlanningSource :one
SELECT snapshot FROM planning_sources WHERE project_id = $1 AND artifact_id = $2 AND id = $3;

-- name: InsertPlanningSource :exec
INSERT INTO planning_sources (id, project_id, artifact_id, parent_source_id, snapshot)
VALUES ($1, $2, $3, $4, $5);

-- name: GetPlanningBrief :one
SELECT snapshot FROM planning_briefs WHERE project_id = $1 AND artifact_id = $2 AND id = $3;

-- name: InsertPlanningBrief :exec
INSERT INTO planning_briefs (id, project_id, artifact_id, snapshot) VALUES ($1, $2, $3, $4);

-- name: GetPlanningAnalysis :one
SELECT snapshot FROM planning_analyses WHERE project_id = $1 AND artifact_id = $2 AND id = $3;

-- name: InsertPlanningAnalysis :exec
INSERT INTO planning_analyses (id, project_id, artifact_id, source_id, brief_id, snapshot)
VALUES ($1, $2, $3, $4, $5, $6);

-- name: GetPlanningWorkspace :one
SELECT * FROM planning_workspaces WHERE project_id = $1 AND artifact_id = $2;

-- name: SavePlanningWorkspace :one
INSERT INTO planning_workspaces (
    project_id, artifact_id, version, source_id, brief_id, analysis_id,
    direction_set_id, direction_id, outline_id, approved_outline_id
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
ON CONFLICT (project_id, artifact_id) DO UPDATE SET
    version = excluded.version, updated_at = clock_timestamp(),
    source_id = excluded.source_id, brief_id = excluded.brief_id, analysis_id = excluded.analysis_id,
    direction_set_id = excluded.direction_set_id, direction_id = excluded.direction_id,
    outline_id = excluded.outline_id, approved_outline_id = excluded.approved_outline_id
RETURNING *;

-- name: CountActivePlanningJobs :one
SELECT count(*) FROM planning_jobs WHERE owner_id = $1 AND status IN ('queued', 'running');

-- Reuse immutable snapshots but register each new key separately. Only a
-- provider-backed job can start the TTL, so hits cannot extend it.
-- name: ReuseContentAnalysis :one
INSERT INTO planning_jobs (
    id, owner_id, project_id, artifact_id, kind, status, idempotency_key,
    request_hash, base_workspace_version, source_id, brief_id, provider_mode,
    content_input, result_type, result_id
)
SELECT sqlc.arg(job_id)::uuid, j.owner_id, j.project_id, j.artifact_id, 'analysis',
    'succeeded', sqlc.arg(new_key)::uuid, j.request_hash, j.base_workspace_version,
    j.source_id, j.brief_id, j.provider_mode, j.content_input, 'analysis', j.result_id
FROM planning_jobs j
JOIN planning_analyses a ON a.id = j.result_id AND a.project_id = j.project_id
    AND a.artifact_id = j.artifact_id AND a.source_id = j.source_id AND a.brief_id = j.brief_id
WHERE j.owner_id = sqlc.arg(owner_id) AND j.project_id = sqlc.arg(project_id)
    AND j.artifact_id = sqlc.arg(artifact_id) AND j.kind = 'analysis'
    AND j.status = 'succeeded' AND j.calls_started > 0 AND j.content_input IS NOT NULL
    AND j.updated_at > clock_timestamp() - interval '15 minutes'
    AND j.request_hash = sqlc.arg(request_hash) AND j.provider_mode = sqlc.arg(provider_mode)
    AND a.snapshot #>> '{provider,configuredModel}' = sqlc.arg(model)::text
ORDER BY j.updated_at DESC LIMIT 1
RETURNING *;

-- name: InsertPlanningJob :one
INSERT INTO planning_jobs (id, owner_id, project_id, artifact_id, kind, idempotency_key, request_hash, base_workspace_version, source_id, brief_id, provider_mode, content_input)
VALUES ($1, $2, $3, $4, 'analysis', $5, $6, $7, $8, $9, $10, $11)
RETURNING *;

-- name: InsertPlanningOutlineJob :one
INSERT INTO planning_jobs (
    id, owner_id, project_id, artifact_id, kind, idempotency_key, request_hash,
    base_workspace_version, analysis_id, brief_id, direction_set_id, direction_id, provider_mode
) VALUES ($1, $2, $3, $4, 'outline', $5, $6, $7, $8, $9, $10, $11, $12)
RETURNING *;

-- name: GetPlanningOutline :one
SELECT snapshot FROM planning_outlines WHERE project_id = $1 AND artifact_id = $2 AND id = $3;

-- name: InsertPlanningOutline :exec
INSERT INTO planning_outlines (id, project_id, artifact_id, analysis_id, brief_id, direction_set_id, direction_id, snapshot)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8);

-- name: UpdatePlanningOutlineSnapshot :exec
UPDATE planning_outlines SET snapshot = $4
WHERE project_id = $1 AND artifact_id = $2 AND id = $3;

-- name: GetPlanningJobByKey :one
SELECT * FROM planning_jobs
WHERE owner_id = $1 AND project_id = $2 AND artifact_id = $3 AND kind = $4 AND idempotency_key = $5;

-- name: GetPlanningJob :one
SELECT * FROM planning_jobs WHERE owner_id = $1 AND project_id = $2 AND artifact_id = $3 AND id = $4;

-- name: GetPlanningAnalysisOrigin :one
SELECT source_id, brief_id, base_workspace_version, content_input,
    COALESCE(j.id = (SELECT latest.id FROM planning_jobs latest
        WHERE latest.owner_id = j.owner_id AND latest.project_id = j.project_id AND latest.artifact_id = j.artifact_id
          AND latest.base_workspace_version = j.base_workspace_version AND latest.content_input IS NOT NULL
        ORDER BY latest.created_at DESC, latest.id DESC LIMIT 1), false)::boolean AS latest_content
FROM planning_jobs j
WHERE j.owner_id = $1 AND j.project_id = $2 AND j.artifact_id = $3 AND j.result_id = $4 AND result_type = 'analysis'
ORDER BY j.created_at DESC, j.id DESC LIMIT 1;

-- name: GetPlanningOutlineOrigin :one
SELECT analysis_id, brief_id, direction_set_id, direction_id, base_workspace_version FROM planning_jobs
WHERE owner_id = $1 AND project_id = $2 AND artifact_id = $3 AND result_id = $4 AND result_type = 'outline';

-- name: ListPlanningJobs :many
SELECT * FROM planning_jobs
WHERE owner_id = $1 AND project_id = $2 AND artifact_id = $3
    AND (sqlc.narg(kind)::text IS NULL OR kind = sqlc.narg(kind))
    AND (sqlc.narg(idempotency_key)::uuid IS NULL OR idempotency_key = sqlc.narg(idempotency_key))
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(page_size);

-- name: ClaimPlanningAnalysisJob :one
WITH candidate AS (
    SELECT id FROM planning_jobs
    WHERE kind = 'analysis' AND (status = 'queued' OR (status = 'running' AND lease_expires_at <= clock_timestamp()))
    ORDER BY created_at, id LIMIT 1 FOR UPDATE SKIP LOCKED
)
UPDATE planning_jobs j SET status = 'running', lease_token = $1,
    lease_expires_at = clock_timestamp() + interval '30 seconds',
    run_started_at = COALESCE(j.run_started_at, clock_timestamp()), updated_at = clock_timestamp()
FROM candidate WHERE j.id = candidate.id RETURNING j.*;

-- name: ClaimPlanningJob :one
WITH candidate AS (
    SELECT id FROM planning_jobs
    WHERE kind IN ('analysis', 'outline') AND (status = 'queued' OR (status = 'running' AND lease_expires_at <= clock_timestamp()))
    ORDER BY created_at, id LIMIT 1 FOR UPDATE SKIP LOCKED
)
UPDATE planning_jobs j SET status = 'running', lease_token = $1,
    lease_expires_at = clock_timestamp() + interval '30 seconds',
    run_started_at = COALESCE(j.run_started_at, clock_timestamp()), updated_at = clock_timestamp()
FROM candidate WHERE j.id = candidate.id RETURNING j.*;

-- name: HeartbeatPlanningJob :execrows
UPDATE planning_jobs SET lease_expires_at = clock_timestamp() + interval '30 seconds'
WHERE id = $1 AND status = 'running' AND lease_token = $2 AND lease_expires_at > clock_timestamp();

-- name: MarkPlanningProviderCall :execrows
UPDATE planning_jobs SET calls_started = sqlc.arg(attempt), updated_at = clock_timestamp()
WHERE id = sqlc.arg(id) AND status = 'running' AND lease_token = sqlc.arg(lease_token) AND lease_expires_at > clock_timestamp()
    AND calls_started = sqlc.arg(attempt)::integer - 1 AND checkpoint IS NULL;

-- name: CheckpointPlanningAnalysis :execrows
UPDATE planning_jobs SET checkpoint = sqlc.arg(checkpoint), updated_at = clock_timestamp()
WHERE id = sqlc.arg(id) AND status = 'running' AND lease_token = sqlc.arg(lease_token) AND lease_expires_at > clock_timestamp()
    AND checkpoint IS NULL;

-- name: CheckpointPlanningOutline :execrows
UPDATE planning_jobs SET checkpoint = sqlc.arg(checkpoint), updated_at = clock_timestamp()
WHERE id = sqlc.arg(id) AND status = 'running' AND lease_token = sqlc.arg(lease_token) AND lease_expires_at > clock_timestamp()
    AND checkpoint IS NULL;

-- name: SucceedPlanningAnalysis :execrows
UPDATE planning_jobs SET status = 'succeeded', result_type = 'analysis', result_id = $3, brief_id = COALESCE(sqlc.narg(resolved_brief_id)::uuid, brief_id),
    checkpoint = NULL, lease_token = NULL, lease_expires_at = NULL, updated_at = clock_timestamp()
WHERE id = $1 AND status = 'running' AND lease_token = $2 AND lease_expires_at > clock_timestamp() AND checkpoint IS NOT NULL;

-- name: SucceedPlanningOutline :execrows
UPDATE planning_jobs SET status = 'succeeded', result_type = 'outline', result_id = $3,
    checkpoint = NULL, lease_token = NULL, lease_expires_at = NULL, updated_at = clock_timestamp()
WHERE id = $1 AND status = 'running' AND lease_token = $2 AND lease_expires_at > clock_timestamp() AND checkpoint IS NOT NULL;

-- name: FailPlanningJob :execrows
UPDATE planning_jobs SET status = 'failed', error = $3,
    lease_token = NULL, lease_expires_at = NULL, updated_at = clock_timestamp()
WHERE id = $1 AND status = 'running' AND lease_token = $2 AND lease_expires_at > clock_timestamp() AND checkpoint IS NULL;
