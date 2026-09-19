-- +goose Up

-- Supabase is used only to host PostgreSQL. Authentication is implemented
-- by the application and user accounts live in public.users.

CREATE TABLE public.users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email TEXT NOT NULL UNIQUE
        CHECK (email = lower(btrim(email)) AND char_length(email) BETWEEN 3 AND 320),
    password_hash TEXT NOT NULL CHECK (char_length(password_hash) >= 20),
    display_name TEXT NOT NULL
        CHECK (display_name = btrim(display_name) AND char_length(display_name) BETWEEN 1 AND 100),
    status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'disabled')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_login_at TIMESTAMPTZ
);

CREATE TABLE public.projects (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    owner_id UUID NOT NULL REFERENCES public.users(id) ON DELETE RESTRICT,
    name TEXT NOT NULL CHECK (name = btrim(name) AND char_length(name) BETWEEN 1 AND 120),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX projects_owner_updated_idx
    ON public.projects (owner_id, updated_at DESC, id);

CREATE TABLE public.documents (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id UUID NOT NULL UNIQUE REFERENCES public.projects(id) ON DELETE CASCADE,
    revision INTEGER NOT NULL DEFAULT 1 CHECK (revision >= 1),
    spec JSONB NOT NULL CHECK (jsonb_typeof(spec) = 'object'),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (project_id, id)
);

CREATE TABLE public.document_versions (
    document_id UUID NOT NULL REFERENCES public.documents(id) ON DELETE CASCADE,
    revision INTEGER NOT NULL CHECK (revision >= 1),
    spec JSONB NOT NULL CHECK (jsonb_typeof(spec) = 'object'),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (document_id, revision)
);

CREATE TABLE public.assets (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id UUID NOT NULL REFERENCES public.projects(id) ON DELETE CASCADE,
    storage_bucket TEXT NOT NULL DEFAULT 'assets' CHECK (char_length(btrim(storage_bucket)) > 0),
    storage_path TEXT NOT NULL CHECK (char_length(btrim(storage_path)) > 0),
    mime_type TEXT NOT NULL CHECK (char_length(btrim(mime_type)) > 0),
    size_bytes BIGINT NOT NULL CHECK (size_bytes >= 0),
    content_hash TEXT NOT NULL CHECK (content_hash ~ '^[0-9a-f]{64}$'),
    source TEXT NOT NULL CHECK (source IN ('upload', 'generated')),
    prompt TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (storage_bucket, storage_path),
    UNIQUE (project_id, id)
);

CREATE INDEX assets_project_created_idx
    ON public.assets (project_id, created_at DESC, id);

CREATE TABLE public.jobs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id UUID NOT NULL,
    document_id UUID NOT NULL,
    kind TEXT NOT NULL CHECK (kind IN ('generate_image', 'edit_image')),
    status TEXT NOT NULL DEFAULT 'queued'
        CHECK (status IN ('queued', 'running', 'succeeded', 'failed', 'cancelled')),
    idempotency_key TEXT NOT NULL CHECK (char_length(btrim(idempotency_key)) BETWEEN 1 AND 200),
    request_payload JSONB NOT NULL CHECK (jsonb_typeof(request_payload) = 'object'),
    provider TEXT NOT NULL DEFAULT 'mock' CHECK (char_length(btrim(provider)) > 0),
    provider_job_id TEXT,
    target_id TEXT NOT NULL CHECK (char_length(btrim(target_id)) > 0),
    base_revision INTEGER NOT NULL CHECK (base_revision >= 1),
    result_asset_id UUID,
    error_message TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (project_id, idempotency_key),
    FOREIGN KEY (project_id, document_id)
        REFERENCES public.documents(project_id, id) ON DELETE CASCADE,
    FOREIGN KEY (project_id, result_asset_id)
        REFERENCES public.assets(project_id, id) ON DELETE NO ACTION,
    CHECK (status <> 'succeeded' OR result_asset_id IS NOT NULL)
);

CREATE INDEX jobs_document_created_idx
    ON public.jobs (document_id, created_at DESC, id);

CREATE INDEX jobs_result_asset_idx
    ON public.jobs (project_id, result_asset_id) WHERE result_asset_id IS NOT NULL;

-- The frontend does not access the Supabase Data API. RLS with no client
-- policies and revoked client grants keeps these tables backend-only.
ALTER TABLE public.users ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.projects ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.documents ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.document_versions ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.assets ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.jobs ENABLE ROW LEVEL SECURITY;

REVOKE ALL ON TABLE public.users FROM anon, authenticated;
REVOKE ALL ON TABLE public.projects FROM anon, authenticated;
REVOKE ALL ON TABLE public.documents FROM anon, authenticated;
REVOKE ALL ON TABLE public.document_versions FROM anon, authenticated;
REVOKE ALL ON TABLE public.assets FROM anon, authenticated;
REVOKE ALL ON TABLE public.jobs FROM anon, authenticated;

-- +goose Down

DROP TABLE IF EXISTS public.jobs;
DROP TABLE IF EXISTS public.assets;
DROP TABLE IF EXISTS public.document_versions;
DROP TABLE IF EXISTS public.documents;
DROP TABLE IF EXISTS public.projects;
DROP TABLE IF EXISTS public.users;
