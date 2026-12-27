-- name: GetStudioContent :one
SELECT COALESCE(c.version, 0)::bigint AS version,
       COALESCE(c.approved, false)::boolean AS approved,
       COALESCE(c.input, '{}')::jsonb AS input,
       COALESCE(c.draft, '{}')::jsonb AS draft
FROM documents d
JOIN projects p ON p.id = d.project_id
LEFT JOIN studio_content c ON c.artifact_id = d.id AND c.project_id = p.id AND c.owner_id = p.owner_id
WHERE p.owner_id = sqlc.arg(owner_id)::text::uuid
  AND p.id = sqlc.arg(project_id)::text::uuid
  AND d.id = sqlc.arg(artifact_id)::text::uuid;

-- name: StoreStudioContent :one
INSERT INTO studio_content(owner_id, project_id, artifact_id, version, input, draft, approved)
SELECT p.owner_id, p.id, d.id, 1, sqlc.arg(input)::jsonb, sqlc.arg(draft)::jsonb, sqlc.arg(approved)::boolean
FROM documents d JOIN projects p ON p.id = d.project_id
WHERE p.owner_id = sqlc.arg(owner_id)::text::uuid
  AND p.id = sqlc.arg(project_id)::text::uuid
  AND d.id = sqlc.arg(artifact_id)::text::uuid
  AND (sqlc.arg(expected_version)::bigint = 0 OR EXISTS (
    SELECT 1 FROM studio_content c
    WHERE c.owner_id = p.owner_id AND c.project_id = p.id AND c.artifact_id = d.id
      AND c.version = sqlc.arg(expected_version)))
ON CONFLICT (owner_id, project_id, artifact_id) DO UPDATE
SET version = studio_content.version + 1, input = excluded.input, draft = excluded.draft,
    approved = excluded.approved, updated_at = now()
WHERE studio_content.version = sqlc.arg(expected_version)
RETURNING version;
