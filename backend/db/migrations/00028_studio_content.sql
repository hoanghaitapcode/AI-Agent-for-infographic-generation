-- +goose Up
CREATE TABLE public.studio_content (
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
DROP TABLE public.studio_content;
