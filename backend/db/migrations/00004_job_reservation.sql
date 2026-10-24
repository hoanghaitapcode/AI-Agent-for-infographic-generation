-- +goose Up
ALTER TABLE public.jobs
    ADD COLUMN IF NOT EXISTS request_fingerprint TEXT,
    ADD COLUMN IF NOT EXISTS execution_phase TEXT NOT NULL DEFAULT 'completed',
    ADD COLUMN IF NOT EXISTS provider_request_key TEXT;

-- Backfill provider_request_key from job id
UPDATE public.jobs
SET provider_request_key = 'req-' || id::text
WHERE provider_request_key IS NULL;

-- Backfill execution_phase for legacy records
UPDATE public.jobs
SET execution_phase = CASE
    WHEN status = 'succeeded' THEN 'completed'
    WHEN status IN ('failed', 'cancelled') THEN 'failed'
    ELSE 'legacy_unknown'
END
WHERE execution_phase = 'completed' AND status <> 'succeeded';

-- Backfill request_fingerprint from request_payload if available
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_proc WHERE proname = 'sha256') THEN
        UPDATE public.jobs
        SET request_fingerprint = encode(sha256(
            convert_to(project_id::text || ':' || document_id::text || ':' || target_id || ':' || base_revision::text || ':' || COALESCE(request_payload->>'prompt', ''), 'UTF8')
        ), 'hex')
        WHERE request_fingerprint IS NULL AND request_payload IS NOT NULL;
    ELSE
        BEGIN
            CREATE EXTENSION IF NOT EXISTS pgcrypto;
            UPDATE public.jobs
            SET request_fingerprint = encode(digest(
                (project_id::text || ':' || document_id::text || ':' || target_id || ':' || base_revision::text || ':' || COALESCE(request_payload->>'prompt', ''))::bytea,
                'sha256'
            ), 'hex')
            WHERE request_fingerprint IS NULL AND request_payload IS NOT NULL;
        EXCEPTION WHEN OTHERS THEN
            NULL;
        END;
    END IF;
END $$;
-- +goose StatementEnd

-- +goose Down
ALTER TABLE public.jobs
    DROP COLUMN IF EXISTS provider_request_key,
    DROP COLUMN IF EXISTS execution_phase,
    DROP COLUMN IF EXISTS request_fingerprint;
