-- +goose Up
-- Some installations recorded the earlier content-analysis migration as 28.
-- Leave its planning jobs and the separate billing migrations (29-31) intact.
CREATE TABLE IF NOT EXISTS public.studio_content (
    owner_id uuid NOT NULL REFERENCES public.users(id) ON DELETE CASCADE,
    project_id uuid NOT NULL REFERENCES public.projects(id) ON DELETE CASCADE,
    artifact_id uuid NOT NULL REFERENCES public.documents(id) ON DELETE CASCADE,
    version bigint NOT NULL CHECK (version > 0),
    input jsonb NOT NULL,
    draft jsonb NOT NULL,
    approved boolean NOT NULL DEFAULT false,
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (owner_id, project_id, artifact_id)
);
ALTER TABLE public.studio_content ENABLE ROW LEVEL SECURITY;
REVOKE ALL ON TABLE public.studio_content FROM PUBLIC, anon, authenticated;

-- +goose Down
-- The canonical migration 28 owns this table. A rollback must retain saved work.
SELECT 1;
