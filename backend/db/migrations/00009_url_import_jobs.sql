-- S4-01b: URL import jobs carry the submitted address until the job runs.
-- The column is data, never logged; provenance on the created source keeps a
-- separate server-owned copy.

-- +goose Up
ALTER TABLE public.planning_jobs ADD COLUMN submitted_url TEXT;
ALTER TABLE public.planning_jobs
    ADD CONSTRAINT planning_jobs_url_import_url CHECK (kind <> 'url_import' OR submitted_url IS NOT NULL);

-- +goose Down
ALTER TABLE public.planning_jobs DROP CONSTRAINT planning_jobs_url_import_url;
ALTER TABLE public.planning_jobs DROP COLUMN submitted_url;
