-- +goose Up
ALTER TABLE public.documents DROP CONSTRAINT IF EXISTS documents_project_id_key;
-- Down retains metadata. On re-application, only backfill a newly added name
-- column, preserving any names and drafts already saved by the application.
-- +goose StatementBegin
DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM information_schema.columns
        WHERE table_schema = 'public' AND table_name = 'documents' AND column_name = 'name') THEN
        ALTER TABLE public.documents ADD COLUMN name TEXT NOT NULL DEFAULT 'Artifact'
            CHECK (name = btrim(name) AND char_length(name) BETWEEN 1 AND 120);
        UPDATE public.documents d SET name = p.name
        FROM public.projects p WHERE p.id = d.project_id;
    END IF;
END $$;
-- +goose StatementEnd
ALTER TABLE public.documents ADD COLUMN IF NOT EXISTS last_prompt TEXT NOT NULL DEFAULT ''
    CHECK (char_length(last_prompt) <= 2000);

-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
    -- Serialize the check with document writes before restoring uniqueness.
    LOCK TABLE public.documents IN ACCESS EXCLUSIVE MODE;
    IF EXISTS (SELECT 1 FROM public.documents GROUP BY project_id HAVING count(*) > 1) THEN
        RAISE EXCEPTION 'Cannot roll back artifacts: a project has multiple documents';
    END IF;
    -- Keep metadata columns so a rollback never discards names or prompt drafts.
    ALTER TABLE public.documents ADD CONSTRAINT documents_project_id_key UNIQUE (project_id);
END $$;
-- +goose StatementEnd
