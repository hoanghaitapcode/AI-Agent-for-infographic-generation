-- +goose Up
-- S4-07: one batch turns an approved outline into one output artifact per page.
-- The batch row is also the durable dispatch record: the coordinator derives
-- pending work from committed page states, so nothing is lost across restarts.
CREATE TABLE public.generation_batches (
    id UUID PRIMARY KEY,
    owner_id UUID NOT NULL REFERENCES public.users(id) ON DELETE CASCADE,
    project_id UUID NOT NULL,
    artifact_id UUID NOT NULL,
    approved_outline_id UUID NOT NULL,
    content_hash TEXT NOT NULL CHECK (char_length(content_hash) BETWEEN 1 AND 128),
    base_workspace_version BIGINT NOT NULL CHECK (base_workspace_version > 0),
    compiler_version TEXT NOT NULL CHECK (char_length(compiler_version) BETWEEN 1 AND 32),
    provider_mode TEXT NOT NULL CHECK (provider_mode IN ('real', 'mock')),
    status TEXT NOT NULL DEFAULT 'running'
        CHECK (status IN ('running', 'paused', 'needs_attention', 'completed', 'abandoned')),
    idempotency_key UUID NOT NULL,
    request_hash BYTEA NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    UNIQUE (owner_id, project_id, artifact_id, idempotency_key),
    -- Deleting the source artifact or project removes the batch, which stops dispatch.
    FOREIGN KEY (project_id, artifact_id) REFERENCES public.documents(project_id, id) ON DELETE CASCADE
);

-- At most one batch per project may hold the generation slot.
CREATE UNIQUE INDEX generation_batches_active_project_idx ON public.generation_batches (project_id)
    WHERE status IN ('running', 'paused', 'needs_attention');
CREATE INDEX generation_batches_scope_idx
    ON public.generation_batches (owner_id, project_id, artifact_id, created_at DESC, id DESC);

CREATE TABLE public.generation_batch_pages (
    batch_id UUID NOT NULL REFERENCES public.generation_batches(id) ON DELETE CASCADE,
    page_index INTEGER NOT NULL CHECK (page_index BETWEEN 0 AND 4),
    page_id TEXT NOT NULL CHECK (char_length(page_id) BETWEEN 1 AND 64),
    title TEXT NOT NULL CHECK (char_length(title) BETWEEN 1 AND 300),
    -- No foreign key: a deleted output artifact is reported, never recreated.
    output_artifact_id UUID NOT NULL,
    target_id TEXT NOT NULL CHECK (char_length(target_id) BETWEEN 1 AND 64),
    base_revision INTEGER NOT NULL CHECK (base_revision >= 1),
    prompt TEXT NOT NULL CHECK (char_length(prompt) BETWEEN 1 AND 2000),
    prompt_hash TEXT NOT NULL CHECK (prompt_hash ~ '^[0-9a-f]{64}$'),
    attempt INTEGER NOT NULL DEFAULT 0 CHECK (attempt BETWEEN 0 AND 3),
    image_idempotency_key TEXT,
    image_job_id UUID,
    asset_id UUID,
    state TEXT NOT NULL DEFAULT 'pending'
        CHECK (state IN ('pending', 'dispatching', 'generating', 'succeeded', 'failed', 'unknown', 'cancelled')),
    error JSONB,
    application TEXT NOT NULL DEFAULT 'none' CHECK (application IN ('none', 'applied')),
    applied_revision INTEGER,
    apply_idempotency_key UUID,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY (batch_id, page_id),
    UNIQUE (batch_id, page_index),
    CHECK ((state = 'succeeded') = (asset_id IS NOT NULL)),
    CHECK ((state IN ('failed', 'unknown')) = (error IS NOT NULL)),
    -- The image request key is committed before the image module is called.
    CHECK (state NOT IN ('dispatching', 'generating') OR image_idempotency_key IS NOT NULL),
    CHECK (state <> 'generating' OR image_job_id IS NOT NULL),
    CHECK ((application = 'applied') = (applied_revision IS NOT NULL)),
    CHECK (application = 'none' OR state = 'succeeded')
);

-- Batches contain user copy and are accessible only through the backend.
ALTER TABLE public.generation_batches ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.generation_batch_pages ENABLE ROW LEVEL SECURITY;
REVOKE ALL ON TABLE public.generation_batches, public.generation_batch_pages FROM anon, authenticated;

-- +goose Down
DROP TABLE public.generation_batch_pages;
DROP TABLE public.generation_batches;
