-- +goose Up
CREATE TABLE public.planning_sources (
    id UUID PRIMARY KEY,
    project_id UUID NOT NULL,
    artifact_id UUID NOT NULL,
    parent_source_id UUID,
    snapshot JSONB NOT NULL,
    UNIQUE (project_id, artifact_id, id),
    FOREIGN KEY (project_id, artifact_id) REFERENCES public.documents(project_id, id) ON DELETE CASCADE,
    FOREIGN KEY (project_id, artifact_id, parent_source_id) REFERENCES public.planning_sources(project_id, artifact_id, id)
);

CREATE TABLE public.planning_briefs (
    id UUID PRIMARY KEY,
    project_id UUID NOT NULL,
    artifact_id UUID NOT NULL,
    snapshot JSONB NOT NULL,
    UNIQUE (project_id, artifact_id, id),
    FOREIGN KEY (project_id, artifact_id) REFERENCES public.documents(project_id, id) ON DELETE CASCADE
);

CREATE TABLE public.planning_analyses (
    id UUID PRIMARY KEY,
    project_id UUID NOT NULL,
    artifact_id UUID NOT NULL,
    source_id UUID NOT NULL,
    brief_id UUID NOT NULL,
    snapshot JSONB NOT NULL,
    UNIQUE (project_id, artifact_id, id),
    FOREIGN KEY (project_id, artifact_id) REFERENCES public.documents(project_id, id) ON DELETE CASCADE,
    FOREIGN KEY (project_id, artifact_id, source_id) REFERENCES public.planning_sources(project_id, artifact_id, id),
    FOREIGN KEY (project_id, artifact_id, brief_id) REFERENCES public.planning_briefs(project_id, artifact_id, id)
);

CREATE TABLE public.planning_workspaces (
    project_id UUID NOT NULL,
    artifact_id UUID NOT NULL,
    version BIGINT NOT NULL CHECK (version > 0),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    source_id UUID,
    brief_id UUID,
    analysis_id UUID,
    direction_set_id UUID,
    direction_id TEXT,
    outline_id UUID,
    approved_outline_id UUID,
    PRIMARY KEY (project_id, artifact_id),
    FOREIGN KEY (project_id, artifact_id) REFERENCES public.documents(project_id, id) ON DELETE CASCADE,
    FOREIGN KEY (project_id, artifact_id, source_id) REFERENCES public.planning_sources(project_id, artifact_id, id),
    FOREIGN KEY (project_id, artifact_id, brief_id) REFERENCES public.planning_briefs(project_id, artifact_id, id),
    FOREIGN KEY (project_id, artifact_id, analysis_id) REFERENCES public.planning_analyses(project_id, artifact_id, id)
);

CREATE TABLE public.planning_mutations (
    owner_id UUID NOT NULL REFERENCES public.users(id) ON DELETE CASCADE,
    project_id UUID NOT NULL,
    artifact_id UUID NOT NULL,
    operation TEXT NOT NULL,
    idempotency_key UUID NOT NULL,
    request_hash BYTEA NOT NULL,
    response JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY (owner_id, project_id, artifact_id, operation, idempotency_key),
    FOREIGN KEY (project_id, artifact_id) REFERENCES public.documents(project_id, id) ON DELETE CASCADE
);

CREATE TABLE public.planning_jobs (
    id UUID PRIMARY KEY,
    owner_id UUID NOT NULL REFERENCES public.users(id) ON DELETE CASCADE,
    project_id UUID NOT NULL,
    artifact_id UUID NOT NULL,
    kind TEXT NOT NULL CHECK (kind IN ('analysis', 'url_import', 'outline')),
    status TEXT NOT NULL DEFAULT 'queued' CHECK (status IN ('queued', 'running', 'succeeded', 'failed', 'cancelled')),
    idempotency_key UUID NOT NULL,
    request_hash BYTEA NOT NULL,
    base_workspace_version BIGINT NOT NULL CHECK (base_workspace_version >= 0),
    source_id UUID,
    brief_id UUID,
    result_type TEXT,
    result_id UUID,
    error JSONB,
    provider_mode TEXT NOT NULL CHECK (provider_mode IN ('real', 'mock', 'none')),
    lease_token UUID,
    lease_expires_at TIMESTAMPTZ,
    run_started_at TIMESTAMPTZ,
    calls_started INTEGER NOT NULL DEFAULT 0 CHECK (calls_started BETWEEN 0 AND 2),
    checkpoint JSONB,
    created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    UNIQUE (owner_id, project_id, artifact_id, kind, idempotency_key),
    FOREIGN KEY (project_id, artifact_id) REFERENCES public.documents(project_id, id) ON DELETE CASCADE,
    FOREIGN KEY (project_id, artifact_id, source_id) REFERENCES public.planning_sources(project_id, artifact_id, id),
    FOREIGN KEY (project_id, artifact_id, brief_id) REFERENCES public.planning_briefs(project_id, artifact_id, id),
    CHECK (kind <> 'analysis' OR (source_id IS NOT NULL AND brief_id IS NOT NULL AND provider_mode <> 'none')),
    CHECK ((status = 'running') = (lease_token IS NOT NULL AND lease_expires_at IS NOT NULL)),
    CHECK ((status = 'succeeded') = (result_id IS NOT NULL AND result_type IS NOT NULL)),
    CHECK (result_type IS NULL OR result_type = CASE kind WHEN 'url_import' THEN 'source' ELSE kind END),
    CHECK ((status = 'failed') = (error IS NOT NULL))
);

CREATE INDEX planning_jobs_ready_idx ON public.planning_jobs (kind, created_at, id) WHERE status IN ('queued', 'running');
CREATE INDEX planning_jobs_owner_active_idx ON public.planning_jobs (owner_id) WHERE status IN ('queued', 'running');
CREATE INDEX planning_jobs_scope_idx ON public.planning_jobs (owner_id, project_id, artifact_id, created_at DESC, id DESC);

-- Planning snapshots contain user content and are accessible only through the backend.
ALTER TABLE public.planning_sources ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.planning_briefs ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.planning_analyses ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.planning_workspaces ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.planning_mutations ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.planning_jobs ENABLE ROW LEVEL SECURITY;

REVOKE ALL ON TABLE public.planning_sources, public.planning_briefs, public.planning_analyses,
    public.planning_workspaces, public.planning_mutations, public.planning_jobs FROM anon, authenticated;

-- +goose Down
DROP TABLE public.planning_jobs;
DROP TABLE public.planning_mutations;
DROP TABLE public.planning_workspaces;
DROP TABLE public.planning_analyses;
DROP TABLE public.planning_briefs;
DROP TABLE public.planning_sources;
