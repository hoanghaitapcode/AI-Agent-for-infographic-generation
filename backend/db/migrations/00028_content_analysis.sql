-- +goose Up
-- A content analysis carries its own immutable request until the worker
-- resolves and inserts the final brief atomically with the analysis.
ALTER TABLE public.planning_jobs
    ADD COLUMN content_input jsonb,
    DROP CONSTRAINT planning_jobs_check,
    ADD CONSTRAINT planning_jobs_analysis_refs_check CHECK (
        (content_input IS NULL OR kind = 'analysis') AND
        (kind <> 'analysis' OR (
            source_id IS NOT NULL AND provider_mode <> 'none'
            AND (brief_id IS NOT NULL OR (content_input IS NOT NULL AND status <> 'succeeded'))
        ))
    );

-- +goose Down
-- Refuse rollback while any jobs still depend on the request.
ALTER TABLE public.planning_jobs
    DROP CONSTRAINT planning_jobs_analysis_refs_check,
    ADD CONSTRAINT planning_jobs_check CHECK (
        kind <> 'analysis' OR (source_id IS NOT NULL AND brief_id IS NOT NULL AND provider_mode <> 'none')
    ),
    DROP COLUMN content_input;
