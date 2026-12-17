-- +goose Up
ALTER TABLE public.generation_batch_pages
    ADD COLUMN design_snapshot jsonb
    CHECK (design_snapshot IS NULL OR jsonb_typeof(design_snapshot) = 'object');

-- +goose Down
-- +goose StatementBegin
DO $guard$
BEGIN
    LOCK TABLE public.generation_batch_pages IN ACCESS EXCLUSIVE MODE;
    IF EXISTS (
        SELECT 1 FROM public.generation_batch_pages p
        JOIN public.generation_batches b ON b.id = p.batch_id
        WHERE p.design_snapshot IS NOT NULL AND b.status IN ('running', 'paused', 'needs_attention')
    ) THEN
        RAISE EXCEPTION 'Drain active Batch runs that use design snapshots before rollback';
    END IF;
END $guard$;
-- +goose StatementEnd
ALTER TABLE public.generation_batch_pages DROP COLUMN design_snapshot;
