-- +goose Up
CREATE TABLE public.mcp_requests (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    owner_id UUID NOT NULL REFERENCES public.users(id) ON DELETE RESTRICT,
    project_id UUID NOT NULL REFERENCES public.projects(id) ON DELETE CASCADE,
    idempotency_key TEXT NOT NULL,
    fingerprint BYTEA NOT NULL,
    artifact_id UUID NOT NULL,
    target_id TEXT NOT NULL,
    base_revision INTEGER NOT NULL,
    UNIQUE (owner_id, project_id, idempotency_key)
);

ALTER TABLE public.mcp_requests ENABLE ROW LEVEL SECURITY;
REVOKE ALL ON TABLE public.mcp_requests FROM anon, authenticated;

-- +goose Down
DROP TABLE public.mcp_requests;
