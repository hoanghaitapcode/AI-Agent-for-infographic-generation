-- +goose Up
ALTER TABLE public.generation_batch_pages
    ADD COLUMN design_snapshot jsonb
    CHECK (design_snapshot IS NULL OR jsonb_typeof(design_snapshot) = 'object');

-- +goose Down
ALTER TABLE public.generation_batch_pages DROP COLUMN design_snapshot;
