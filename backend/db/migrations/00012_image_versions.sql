-- +goose Up
-- Block completions until the historical rows have been assigned their numbers.
LOCK TABLE public.jobs IN SHARE ROW EXCLUSIVE MODE;

CREATE TABLE public.image_versions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    document_id UUID NOT NULL REFERENCES public.documents(id) ON DELETE CASCADE,
    job_id UUID NOT NULL UNIQUE REFERENCES public.jobs(id) ON DELETE CASCADE,
    asset_id UUID NOT NULL REFERENCES public.assets(id),
    version_number INTEGER NOT NULL CHECK (version_number > 0),
    operation TEXT NOT NULL CHECK (operation IN ('generate', 'edit')),
    parent_version_id UUID,
    created_at TIMESTAMPTZ NOT NULL,
    UNIQUE (document_id, version_number),
    UNIQUE (document_id, id),
    FOREIGN KEY (document_id, parent_version_id)
        REFERENCES public.image_versions(document_id, id),
    CHECK (parent_version_id IS NULL OR (operation = 'edit' AND parent_version_id <> id))
);
ALTER TABLE public.image_versions ENABLE ROW LEVEL SECURITY;
REVOKE ALL ON TABLE public.image_versions FROM anon, authenticated;

-- +goose StatementBegin
DO $$
DECLARE
    migrated BIGINT;
    skipped BIGINT;
BEGIN
    INSERT INTO public.image_versions
        (document_id, job_id, asset_id, version_number, operation, created_at)
    SELECT old.document_id, old.job_id, old.asset_id, old.version_number, old.operation, old.created_at
    FROM (
        SELECT j.document_id, j.id AS job_id, j.result_asset_id AS asset_id,
            row_number() OVER (PARTITION BY j.document_id ORDER BY j.updated_at, j.id) AS version_number,
            CASE j.kind WHEN 'edit_image' THEN 'edit' ELSE 'generate' END AS operation,
            j.updated_at AS created_at
        FROM public.jobs j
        JOIN public.documents d ON d.id = j.document_id AND d.project_id = j.project_id
        JOIN public.assets a ON a.id = j.result_asset_id AND a.project_id = j.project_id
        WHERE j.status = 'succeeded'
    ) old
    WHERE NOT EXISTS (SELECT 1 FROM public.image_versions v WHERE v.job_id = old.job_id)
    ON CONFLICT (job_id) DO NOTHING;
    GET DIAGNOSTICS migrated = ROW_COUNT;

    SELECT count(*) INTO skipped
    FROM public.jobs j
    WHERE j.status = 'succeeded' AND NOT EXISTS (
        SELECT 1 FROM public.image_versions v WHERE v.job_id = j.id
    );
    RAISE NOTICE 'Image versions backfill: % migrated, % skipped due to missing links', migrated, skipped;
END;
$$;
-- +goose StatementEnd

-- The worker and the inline polling path commit the version with the job.
-- Future edit jobs freeze sourceAssetId and parentVersionId in request_payload.
-- +goose StatementBegin
CREATE FUNCTION public.record_image_version() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog, public AS $$
BEGIN
    -- Serialize completions per artifact without updating the document revision.
    PERFORM 1 FROM public.documents WHERE id = NEW.document_id FOR NO KEY UPDATE;
    INSERT INTO public.image_versions
        (document_id, job_id, asset_id, version_number, operation, parent_version_id, created_at)
    VALUES (
        NEW.document_id, NEW.id, NEW.result_asset_id,
        (SELECT COALESCE(max(version_number), 0) + 1 FROM public.image_versions WHERE document_id = NEW.document_id),
        CASE NEW.kind WHEN 'edit_image' THEN 'edit' ELSE 'generate' END,
        CASE WHEN NEW.kind = 'edit_image' THEN (NEW.request_payload->>'parentVersionId')::uuid END,
        clock_timestamp()
    )
    ON CONFLICT (job_id) DO NOTHING;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER record_image_version
AFTER INSERT OR UPDATE OF status ON public.jobs
FOR EACH ROW WHEN (NEW.status = 'succeeded')
EXECUTE FUNCTION public.record_image_version();

-- +goose Down
DROP TRIGGER record_image_version ON public.jobs;
DROP FUNCTION public.record_image_version();
DROP TABLE public.image_versions;
