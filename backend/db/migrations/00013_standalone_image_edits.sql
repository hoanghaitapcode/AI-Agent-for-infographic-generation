-- +goose Up
ALTER TABLE public.jobs
    ALTER COLUMN target_id DROP NOT NULL,
    ALTER COLUMN base_revision DROP NOT NULL,
    ADD CONSTRAINT jobs_generate_requires_target_revision CHECK (
        (target_id IS NOT NULL AND base_revision IS NOT NULL)
        OR (kind = 'edit_image' AND target_id IS NULL AND base_revision IS NULL)
    );

-- Restore standalone edits after a previous downgrade. The reserved value is
-- not a usable frame ID; we only use it to satisfy the previous schema.
UPDATE public.jobs
SET target_id = NULL, base_revision = NULL
WHERE kind = 'edit_image' AND target_id = '!standalone-image-edit' AND base_revision = 1;

-- +goose Down
-- Pause new edit admission and let the edit-aware workers drain before
-- downgrading. An old worker could take an active edit as a generate job.
LOCK TABLE public.jobs IN ACCESS EXCLUSIVE MODE;
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM public.jobs WHERE kind = 'edit_image' AND status IN ('queued', 'running')) THEN
        RAISE EXCEPTION 'cannot downgrade with active image edits; pause admission and drain edit jobs first'
            USING ERRCODE = '55000';
    END IF;
END;
$$;
-- +goose StatementEnd

-- Keep completed/failed jobs, result assets, and version links. Do not update
-- status or invent a real frame or document revision for historical edits.
UPDATE public.jobs
SET target_id = '!standalone-image-edit', base_revision = 1
WHERE kind = 'edit_image' AND target_id IS NULL AND base_revision IS NULL;

ALTER TABLE public.jobs
    ALTER COLUMN target_id SET NOT NULL,
    ALTER COLUMN base_revision SET NOT NULL,
    DROP CONSTRAINT jobs_generate_requires_target_revision;
