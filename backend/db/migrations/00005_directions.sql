-- +goose Up
CREATE TABLE public.planning_direction_sets (
    id UUID PRIMARY KEY,
    project_id UUID NOT NULL,
    artifact_id UUID NOT NULL,
    analysis_id UUID NOT NULL,
    brief_id UUID NOT NULL,
    snapshot JSONB NOT NULL,
    UNIQUE (project_id, artifact_id, id),
    FOREIGN KEY (project_id, artifact_id) REFERENCES public.documents(project_id, id) ON DELETE CASCADE,
    FOREIGN KEY (project_id, artifact_id, analysis_id) REFERENCES public.planning_analyses(project_id, artifact_id, id),
    FOREIGN KEY (project_id, artifact_id, brief_id) REFERENCES public.planning_briefs(project_id, artifact_id, id)
);

ALTER TABLE public.planning_workspaces
    ADD CONSTRAINT planning_workspace_direction_set_fk
        FOREIGN KEY (project_id, artifact_id, direction_set_id)
        REFERENCES public.planning_direction_sets(project_id, artifact_id, id),
    ADD CONSTRAINT planning_workspace_direction_pair_check
        CHECK ((direction_set_id IS NULL) = (direction_id IS NULL));

ALTER TABLE public.planning_direction_sets ENABLE ROW LEVEL SECURITY;
REVOKE ALL ON TABLE public.planning_direction_sets FROM anon, authenticated;

-- +goose Down
ALTER TABLE public.planning_workspaces
    DROP CONSTRAINT planning_workspace_direction_set_fk,
    DROP CONSTRAINT planning_workspace_direction_pair_check;
UPDATE public.planning_workspaces
SET direction_set_id = NULL, direction_id = NULL, outline_id = NULL, approved_outline_id = NULL,
    version = version + 1, updated_at = clock_timestamp()
WHERE direction_set_id IS NOT NULL OR direction_id IS NOT NULL;
DROP TABLE public.planning_direction_sets;
