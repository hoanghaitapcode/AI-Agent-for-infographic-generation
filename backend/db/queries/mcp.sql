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

-- name: RecordMCPExportHash :exec
INSERT INTO public.mcp_png_fingerprints (version_id, content_hash, source_asset_id)
VALUES ($1, $2, sqlc.narg(source_asset_id)) ON CONFLICT DO NOTHING;

-- name: MatchMCPImageVersions :many
SELECT v.id, v.version_number, p.id AS project_id, d.id AS artifact_id,
       p.name AS project_name, COALESCE(to_jsonb(d)->>'name', '')::text AS artifact_name
FROM public.image_versions v
JOIN public.documents d ON d.id = v.document_id
JOIN public.projects p ON p.id = d.project_id
JOIN public.assets a ON a.id = v.asset_id AND a.project_id = p.id
WHERE p.owner_id = sqlc.arg(owner_id)
  AND (sqlc.narg(project_id)::uuid IS NULL OR p.id = sqlc.narg(project_id))
  AND (sqlc.narg(artifact_id)::uuid IS NULL OR v.document_id = sqlc.narg(artifact_id))
  AND (a.content_hash = sqlc.arg(content_hash) OR EXISTS (
    SELECT 1 FROM public.mcp_png_fingerprints f WHERE (f.version_id = v.id OR f.source_asset_id = v.asset_id)
      AND f.content_hash = sqlc.arg(content_hash)
  ))
ORDER BY v.created_at DESC, v.version_number DESC, v.id LIMIT 21;

-- name: GetMCPDesignRequest :one
SELECT * FROM public.mcp_requests
WHERE owner_id = $1 AND idempotency_key = $2 AND target_id = $3;

-- name: GetMCPIllustrationOwner :one
SELECT owner_id FROM public.mcp_requests
WHERE id = $1 AND project_id = $2 AND artifact_id = $3
  AND target_id = $4 AND base_revision = $5
  AND starts_with(idempotency_key, sqlc.arg(key_prefix)::text);

-- name: GetMCPDesignSnapshot :one
SELECT v.spec, COALESCE(r.design_plan->>'output', '')::text AS output
FROM public.jobs j
JOIN public.mcp_requests r ON j.idempotency_key = 'mcp:' || r.id::text
  AND j.project_id = r.project_id AND j.document_id = r.artifact_id
  AND j.target_id = r.target_id AND j.base_revision = r.base_revision
JOIN public.document_versions v ON v.document_id = r.artifact_id AND v.revision = r.base_revision
WHERE j.id = sqlc.arg(job_id) AND r.owner_id = sqlc.arg(owner_id)
  AND r.target_id = sqlc.arg(target_id)
  AND starts_with(r.idempotency_key, sqlc.arg(key_prefix)::text);
