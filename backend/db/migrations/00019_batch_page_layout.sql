-- +goose Up
-- Pages can wait across restarts before a job exists. Blank preserves the
-- original prompt and image request key semantics for pre-upgrade pages.
ALTER TABLE public.generation_batch_pages ADD COLUMN layout_id text NOT NULL DEFAULT '';

-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
    LOCK TABLE public.generation_batch_pages IN ACCESS EXCLUSIVE MODE;
    IF EXISTS (SELECT 1 FROM public.generation_batch_pages WHERE layout_id <> '') THEN
        RAISE EXCEPTION 'Reconcile batch layout selections before rolling back 00019';
    END IF;
    ALTER TABLE public.generation_batch_pages DROP COLUMN layout_id;
END $$;
-- +goose StatementEnd
