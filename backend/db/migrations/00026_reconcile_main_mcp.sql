-- +goose Up
-- Versions 21-23 previously belonged to different migrations on the MCP branch.
-- Keep main's canonical migrations unchanged and reconcile missing schema.
ALTER TABLE public.documents ADD COLUMN IF NOT EXISTS last_style_id text NOT NULL DEFAULT '';
ALTER TABLE public.generation_batches ADD COLUMN IF NOT EXISTS style_id text NOT NULL DEFAULT '';
CREATE TABLE IF NOT EXISTS public.image_design_analyses (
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

CREATE INDEX IF NOT EXISTS image_design_analyses_expiry_idx ON public.image_design_analyses (expires_at);
ALTER TABLE public.image_design_analyses ENABLE ROW LEVEL SECURITY;
REVOKE ALL ON TABLE public.image_design_analyses FROM PUBLIC, anon, authenticated;


ALTER TABLE public.generation_batch_pages
    ADD COLUMN IF NOT EXISTS design_snapshot jsonb
    CHECK (design_snapshot IS NULL OR jsonb_typeof(design_snapshot) = 'object');

-- +goose Down
-- The original main migrations own these schema objects. Never drop existing data.
SELECT 1;
