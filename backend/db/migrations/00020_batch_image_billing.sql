-- +goose Up
-- Existing batches are platform jobs. Personal batches keep their original
-- credential reference even if the key is revoked or removed later.
ALTER TABLE public.generation_batches
    ADD COLUMN billing_source text NOT NULL DEFAULT 'platform',
    ADD COLUMN billing_provider text NOT NULL DEFAULT '',
    ADD COLUMN billing_credential_id uuid,
    ADD CONSTRAINT generation_batches_billing_check CHECK (
        (billing_source = 'platform' AND billing_provider = '' AND billing_credential_id IS NULL)
        OR (billing_source = 'user' AND provider_mode = 'real'
            AND billing_provider IN ('gpti2', 'openai', 'gemini') AND billing_credential_id IS NOT NULL)
    );

-- +goose StatementBegin
CREATE FUNCTION public.guard_generation_batch_billing() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF (NEW.owner_id, NEW.billing_source, NEW.billing_provider, NEW.billing_credential_id)
        IS DISTINCT FROM (OLD.owner_id, OLD.billing_source, OLD.billing_provider, OLD.billing_credential_id) THEN
        RAISE EXCEPTION 'Cannot change the billing selection of an accepted batch';
    END IF;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER generation_batch_billing_immutable BEFORE UPDATE OF
    owner_id, billing_source, billing_provider, billing_credential_id ON public.generation_batches
    FOR EACH ROW EXECUTE FUNCTION public.guard_generation_batch_billing();

-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
    LOCK TABLE public.generation_batches IN ACCESS EXCLUSIVE MODE;
    IF EXISTS (SELECT 1 FROM public.generation_batches WHERE billing_source <> 'platform') THEN
        RAISE EXCEPTION 'Cannot remove billing metadata while personal batches exist';
    END IF;
END;
$$;
-- +goose StatementEnd
DROP TRIGGER generation_batch_billing_immutable ON public.generation_batches;
DROP FUNCTION public.guard_generation_batch_billing();
ALTER TABLE public.generation_batches
    DROP CONSTRAINT generation_batches_billing_check,
    DROP COLUMN billing_credential_id,
    DROP COLUMN billing_provider,
    DROP COLUMN billing_source;
