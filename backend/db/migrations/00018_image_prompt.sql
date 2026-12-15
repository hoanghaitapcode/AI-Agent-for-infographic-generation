-- +goose Up
-- Version 15 was used by both the layout and Google branches. Some databases
-- already have the layout schema even though main owns schema version 15 now.
-- +goose StatementBegin
DO $$
DECLARE
    layout_count integer;
    compatible_columns integer;
    prompt_check text;
    variant_check text;
BEGIN
    LOCK TABLE public.documents IN ACCESS EXCLUSIVE MODE;
    SELECT count(*), count(*) FILTER (
        WHERE a.atttypid = 'text'::regtype AND a.attnotnull
          AND pg_get_expr(d.adbin, d.adrelid) = quote_literal('') || '::text'
    )
      INTO layout_count, compatible_columns
      FROM pg_attribute a
      LEFT JOIN pg_attrdef d ON d.adrelid = a.attrelid AND d.adnum = a.attnum
      WHERE a.attrelid = 'public.documents'::regclass AND NOT a.attisdropped
        AND a.attname IN ('last_layout_id', 'last_variant_id');

    SELECT pg_get_constraintdef(oid) INTO prompt_check
      FROM pg_constraint WHERE conrelid = 'public.documents'::regclass
        AND conname = 'documents_last_prompt_check' AND contype = 'c' AND convalidated;
    SELECT pg_get_constraintdef(oid) INTO variant_check
      FROM pg_constraint WHERE conrelid = 'public.documents'::regclass
        AND conname = 'documents_variant_requires_layout' AND contype = 'c' AND convalidated;

    IF layout_count = 0 AND prompt_check = 'CHECK ((char_length(last_prompt) <= 2000))'
       AND NOT EXISTS (SELECT 1 FROM pg_constraint
                       WHERE conrelid = 'public.documents'::regclass
                         AND conname = 'documents_variant_requires_layout') THEN
        RETURN;
    END IF;
    IF compatible_columns = 2 AND prompt_check = 'CHECK ((char_length(last_prompt) <= 10000))'
       AND variant_check = 'CHECK (((last_variant_id = ''''::text) OR (last_layout_id <> ''''::text)))' THEN
        RETURN;
    END IF;
    RAISE EXCEPTION 'Unexpected layout schema; reconcile documents metadata before applying 00018';
END $$;
-- +goose StatementEnd

-- Keep the schema additions visible to sqlc's static analysis.
ALTER TABLE public.documents
    ADD COLUMN IF NOT EXISTS last_layout_id text NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS last_variant_id text NOT NULL DEFAULT '';

-- +goose StatementBegin
DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint
                   WHERE conrelid = 'public.documents'::regclass
                     AND conname = 'documents_variant_requires_layout') THEN
        ALTER TABLE public.documents
            DROP CONSTRAINT documents_last_prompt_check,
            ADD CONSTRAINT documents_last_prompt_check CHECK (char_length(last_prompt) <= 10000),
            ADD CONSTRAINT documents_variant_requires_layout CHECK (last_variant_id = '' OR last_layout_id <> '');
        COMMENT ON CONSTRAINT documents_variant_requires_layout ON public.documents
            IS 'InfoCraft 00018 installed layout schema';
    END IF;
END $$;
-- +goose StatementEnd

-- +goose Down
-- Only undo schema installed by this migration, never preexisting layout data.
-- +goose StatementBegin
DO $$
BEGIN
    LOCK TABLE public.documents IN ACCESS EXCLUSIVE MODE;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint
                   WHERE conrelid = 'public.documents'::regclass
                     AND conname = 'documents_variant_requires_layout'
                     AND obj_description(oid, 'pg_constraint') = 'InfoCraft 00018 installed layout schema') THEN
        RETURN;
    END IF;
    IF EXISTS (SELECT 1 FROM public.documents
               WHERE char_length(last_prompt) > 2000 OR last_layout_id <> '' OR last_variant_id <> '') THEN
        RAISE EXCEPTION 'Archive and reconcile long prompts and layout selections before rolling back 00018';
    END IF;
    ALTER TABLE public.documents
        DROP CONSTRAINT documents_last_prompt_check,
        ADD CONSTRAINT documents_last_prompt_check CHECK (char_length(last_prompt) <= 2000),
        DROP CONSTRAINT documents_variant_requires_layout,
        DROP COLUMN last_layout_id,
        DROP COLUMN last_variant_id;
END $$;
-- +goose StatementEnd
