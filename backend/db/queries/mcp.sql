-- name: GetMCPRequest :one
SELECT * FROM public.mcp_requests
WHERE owner_id = $1 AND project_id = $2 AND idempotency_key = $3;

-- name: CreateMCPRequest :one
INSERT INTO public.mcp_requests
    (owner_id, project_id, idempotency_key, fingerprint, artifact_id, target_id, base_revision, design_plan)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
RETURNING *;

-- name: GetMCPJobID :one
SELECT j.id FROM public.jobs j
JOIN public.projects p ON p.id = j.project_id
WHERE p.id = $1 AND p.owner_id = $2 AND j.idempotency_key = $3 AND j.document_id = $4;

-- name: MCPAccountActive :one
SELECT EXISTS (SELECT 1 FROM public.users WHERE id = $1 AND status = 'active');

-- name: GetMCPDesignRequest :one
SELECT * FROM public.mcp_requests
WHERE owner_id = $1 AND idempotency_key = $2 AND target_id = $3;

-- name: GetMCPIllustrationOwner :one
SELECT owner_id FROM public.mcp_requests
WHERE id = $1 AND project_id = $2 AND artifact_id = $3
  AND target_id = $4 AND base_revision = $5
  AND starts_with(idempotency_key, sqlc.arg(key_prefix)::text);
