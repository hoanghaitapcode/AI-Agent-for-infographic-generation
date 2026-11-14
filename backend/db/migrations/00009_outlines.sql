-- +goose Up
CREATE TABLE public.planning_outlines (
    id UUID PRIMARY KEY,
    project_id UUID NOT NULL,
    artifact_id UUID NOT NULL,
    analysis_id UUID NOT NULL,
    brief_id UUID NOT NULL,
    direction_set_id UUID NOT NULL,
    direction_id TEXT NOT NULL,
    snapshot JSONB NOT NULL,
    UNIQUE (project_id, artifact_id, id),
    FOREIGN KEY (project_id, artifact_id) REFERENCES public.documents(project_id, id) ON DELETE CASCADE,
    FOREIGN KEY (project_id, artifact_id, analysis_id) REFERENCES public.planning_analyses(project_id, artifact_id, id),
    FOREIGN KEY (project_id, artifact_id, brief_id) REFERENCES public.planning_briefs(project_id, artifact_id, id),
    FOREIGN KEY (project_id, artifact_id, direction_set_id) REFERENCES public.planning_direction_sets(project_id, artifact_id, id)
);

ALTER TABLE public.planning_workspaces
    ADD CONSTRAINT planning_workspace_outline_fk
        FOREIGN KEY (project_id, artifact_id, outline_id)
        REFERENCES public.planning_outlines(project_id, artifact_id, id),
    ADD CONSTRAINT planning_workspace_approved_outline_fk
        FOREIGN KEY (project_id, artifact_id, approved_outline_id)
        REFERENCES public.planning_outlines(project_id, artifact_id, id);

ALTER TABLE public.planning_jobs
    ADD COLUMN analysis_id UUID,
    ADD COLUMN direction_set_id UUID,
    ADD COLUMN direction_id TEXT;

ALTER TABLE public.planning_jobs
    ADD CONSTRAINT planning_jobs_analysis_fk
        FOREIGN KEY (project_id, artifact_id, analysis_id)
        REFERENCES public.planning_analyses(project_id, artifact_id, id),
    ADD CONSTRAINT planning_jobs_direction_set_fk
        FOREIGN KEY (project_id, artifact_id, direction_set_id)
        REFERENCES public.planning_direction_sets(project_id, artifact_id, id),
    ADD CONSTRAINT planning_jobs_outline_refs_check
        CHECK (kind <> 'outline' OR (analysis_id IS NOT NULL AND brief_id IS NOT NULL AND direction_set_id IS NOT NULL AND direction_id IS NOT NULL AND provider_mode <> 'none'));

ALTER TABLE public.planning_outlines ENABLE ROW LEVEL SECURITY;
REVOKE ALL ON TABLE public.planning_outlines FROM anon, authenticated;

-- +goose Down
ALTER TABLE public.planning_jobs
    DROP CONSTRAINT IF EXISTS planning_jobs_outline_refs_check,
    DROP CONSTRAINT IF EXISTS planning_jobs_direction_set_fk,
    DROP CONSTRAINT IF EXISTS planning_jobs_analysis_fk,
    DROP COLUMN IF EXISTS direction_id,
    DROP COLUMN IF EXISTS direction_set_id,
    DROP COLUMN IF EXISTS analysis_id;

ALTER TABLE public.planning_workspaces
    DROP CONSTRAINT IF EXISTS planning_workspace_approved_outline_fk,
    DROP CONSTRAINT IF EXISTS planning_workspace_outline_fk;

DROP TABLE public.planning_outlines;
