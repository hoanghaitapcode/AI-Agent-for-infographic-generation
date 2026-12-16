-- +goose Up
CREATE TABLE public.image_design_analyses (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    owner_id uuid NOT NULL REFERENCES public.users(id) ON DELETE CASCADE,
    project_id uuid NOT NULL REFERENCES public.projects(id) ON DELETE CASCADE,
    input_hash text NOT NULL CHECK (input_hash ~ '^[0-9a-f]{64}$'),
    schema_version integer NOT NULL CHECK (schema_version > 0),
    design jsonb NOT NULL CHECK (jsonb_typeof(design) = 'object'),
    created_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL CHECK (expires_at > created_at),
    UNIQUE (owner_id, project_id, input_hash, schema_version)
);

CREATE INDEX image_design_analyses_expiry_idx ON public.image_design_analyses (expires_at);
ALTER TABLE public.image_design_analyses ENABLE ROW LEVEL SECURITY;
REVOKE ALL ON TABLE public.image_design_analyses FROM PUBLIC, anon, authenticated;

-- +goose Down
DROP TABLE public.image_design_analyses;
