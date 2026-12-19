-- +goose Up
-- An outline may precede design selection. Keep the scoped foreign keys
-- for selected directions and the same pair invariant as the workspace.
ALTER TABLE public.planning_jobs
    DROP CONSTRAINT planning_jobs_outline_refs_check,
    ADD CONSTRAINT planning_jobs_outline_refs_check
        CHECK (kind <> 'outline' OR (
            analysis_id IS NOT NULL AND brief_id IS NOT NULL AND provider_mode <> 'none'
            AND (direction_set_id IS NULL) = (direction_id IS NULL)
        ));

ALTER TABLE public.planning_outlines
    ALTER COLUMN direction_set_id DROP NOT NULL,
    ALTER COLUMN direction_id DROP NOT NULL,
    ADD CONSTRAINT planning_outlines_direction_pair_check
        CHECK ((direction_set_id IS NULL) = (direction_id IS NULL));

-- +goose Down
-- Revalidating the old constraints aborts the transaction if there are
-- directionless jobs or drafts. Never discard records or invent a design.
ALTER TABLE public.planning_jobs
    DROP CONSTRAINT planning_jobs_outline_refs_check,
    ADD CONSTRAINT planning_jobs_outline_refs_check
        CHECK (kind <> 'outline' OR (
            analysis_id IS NOT NULL AND brief_id IS NOT NULL AND provider_mode <> 'none'
            AND direction_set_id IS NOT NULL AND direction_id IS NOT NULL
        ));

ALTER TABLE public.planning_outlines
    DROP CONSTRAINT planning_outlines_direction_pair_check,
    ALTER COLUMN direction_set_id SET NOT NULL,
    ALTER COLUMN direction_id SET NOT NULL;
