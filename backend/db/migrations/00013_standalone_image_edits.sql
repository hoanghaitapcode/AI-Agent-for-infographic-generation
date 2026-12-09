-- +goose Up
ALTER TABLE public.jobs
    ALTER COLUMN target_id DROP NOT NULL,
    ALTER COLUMN base_revision DROP NOT NULL,
    ADD CONSTRAINT jobs_generate_requires_target_revision CHECK (
        kind <> 'generate_image' OR (target_id IS NOT NULL AND base_revision IS NOT NULL)
    );

-- +goose Down
ALTER TABLE public.jobs
    ALTER COLUMN target_id SET NOT NULL,
    ALTER COLUMN base_revision SET NOT NULL,
    DROP CONSTRAINT jobs_generate_requires_target_revision;
