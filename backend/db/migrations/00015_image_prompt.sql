-- +goose Up
ALTER TABLE public.documents
    DROP CONSTRAINT documents_last_prompt_check,
    ADD CONSTRAINT documents_last_prompt_check CHECK (char_length(last_prompt) <= 10000),
    ADD COLUMN last_layout_id text NOT NULL DEFAULT '',
    ADD COLUMN last_variant_id text NOT NULL DEFAULT '',
    ADD CONSTRAINT documents_variant_requires_layout CHECK (last_variant_id = '' OR last_layout_id <> '');

-- +goose Down
-- Do not silently discard saved selections or truncate long prompts.
-- +goose StatementBegin
DO $$
BEGIN
    LOCK TABLE public.documents IN ACCESS EXCLUSIVE MODE;
    IF EXISTS (SELECT 1 FROM public.documents
               WHERE char_length(last_prompt) > 2000 OR last_layout_id <> '' OR last_variant_id <> '') THEN
        RAISE EXCEPTION 'Archive and reconcile long prompts and layout selections before rolling back 00015';
    END IF;
END $$;
-- +goose StatementEnd
ALTER TABLE public.documents
    DROP CONSTRAINT documents_last_prompt_check,
    ADD CONSTRAINT documents_last_prompt_check CHECK (char_length(last_prompt) <= 2000),
    DROP CONSTRAINT documents_variant_requires_layout,
    DROP COLUMN last_layout_id,
    DROP COLUMN last_variant_id;
