-- +goose Up
ALTER TABLE public.jobs
    ADD COLUMN IF NOT EXISTS lease_token TEXT,
    ADD COLUMN IF NOT EXISTS lease_expires_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS dispatched_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS staged_result_ref TEXT,
    ADD COLUMN IF NOT EXISTS error_code TEXT;

CREATE INDEX IF NOT EXISTS idx_jobs_claimable
    ON public.jobs (created_at)
    WHERE status = 'queued' OR execution_phase IN ('reserved', 'finalizing', 'dispatching');

-- +goose Down
DROP INDEX IF EXISTS public.idx_jobs_claimable;

ALTER TABLE public.jobs
    DROP COLUMN IF EXISTS error_code,
    DROP COLUMN IF EXISTS staged_result_ref,
    DROP COLUMN IF EXISTS dispatched_at,
    DROP COLUMN IF EXISTS lease_expires_at,
    DROP COLUMN IF EXISTS lease_token;
