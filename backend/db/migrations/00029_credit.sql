-- +goose Up
CREATE TABLE public.credit_accounts (
 owner_id uuid PRIMARY KEY REFERENCES public.users(id),
 customer_id text NOT NULL UNIQUE DEFAULT ('IC_CUS_' || upper(replace(gen_random_uuid()::text,'-',''))),
 available bigint NOT NULL DEFAULT 0 CHECK (available >= 0),
 held bigint NOT NULL DEFAULT 0 CHECK (held >= 0),
 spending_locked boolean NOT NULL DEFAULT false,
 updated_at timestamptz NOT NULL DEFAULT now(),
 CHECK (available + held <= 9007199254740991)
);
CREATE TABLE public.credit_entries (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 owner_id uuid NOT NULL REFERENCES public.credit_accounts(owner_id),
 kind text NOT NULL,
 delta_available bigint NOT NULL,
 delta_held bigint NOT NULL,
 order_id uuid,
 job_id uuid,
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 CHECK ((kind = 'grant' AND order_id IS NOT NULL AND job_id IS NULL AND delta_available > 0 AND delta_held = 0)
 OR (job_id IS NOT NULL AND order_id IS NULL AND (
 (kind = 'hold' AND delta_available < 0 AND delta_held = -delta_available)
 OR (kind = 'release' AND delta_held < 0 AND delta_available = -delta_held)
 OR (kind = 'capture' AND delta_held < 0 AND delta_available BETWEEN 0 AND -delta_held))))
);
CREATE INDEX credit_history ON public.credit_entries (owner_id,created_at DESC,id DESC);
CREATE UNIQUE INDEX grant_once ON public.credit_entries(order_id) WHERE kind='grant';
CREATE UNIQUE INDEX hold_once ON public.credit_entries(job_id) WHERE kind='hold';
CREATE UNIQUE INDEX settle_once ON public.credit_entries(job_id) WHERE kind IN ('capture','release');

-- Keep original references after the associated project is removed.
CREATE TABLE public.credit_authorizations (
 id uuid PRIMARY KEY,
 owner_id uuid NOT NULL REFERENCES public.credit_accounts(owner_id),
 project_id uuid NOT NULL,
 artifact_id uuid NOT NULL,
 operation text NOT NULL CHECK(operation IN ('generate','edit','batch')),
 request_key text NOT NULL CHECK (request_key <> ''),
 batch_id uuid UNIQUE,
 job_id uuid UNIQUE,
 approval jsonb NOT NULL,
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 CHECK ((operation='batch' AND batch_id IS NOT NULL AND job_id IS NULL) OR
        (operation <> 'batch' AND batch_id IS NULL AND job_id IS NOT NULL))
);
CREATE UNIQUE INDEX credit_job_key ON public.credit_authorizations(project_id,request_key) WHERE job_id IS NOT NULL;
CREATE UNIQUE INDEX credit_batch_key ON public.credit_authorizations(owner_id,project_id,artifact_id,request_key) WHERE batch_id IS NOT NULL;

CREATE TABLE public.image_usage (
 job_id uuid PRIMARY KEY,
 authorization_id uuid NOT NULL REFERENCES public.credit_authorizations(id),
 owner_id uuid NOT NULL REFERENCES public.credit_accounts(owner_id),
 project_id uuid NOT NULL,
 artifact_id uuid NOT NULL,
 page_id text,
 state text NOT NULL CHECK (state IN ('held','awaiting_cost','captured','released')),
 reserved_credits bigint NOT NULL CHECK(reserved_credits BETWEEN 1 AND 9007199254740991),
 charged_credits bigint CHECK(charged_credits BETWEEN 0 AND reserved_credits),
 model text NOT NULL,
 size text NOT NULL,
 quality text NOT NULL,
 provider_job_id text,
 submitted_price_vnd bigint CHECK(submitted_price_vnd>=0),
 provider_cost_vnd bigint CHECK(provider_cost_vnd>=0),
 evidence text,
 review_reason text,
 provider_model text,
 delivered_at timestamptz,
 cost_deadline timestamptz,
 next_check_at timestamptz,
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 settled_at timestamptz,
 CHECK ((state IN ('captured','released')) = (charged_credits IS NOT NULL)),
 CHECK (state<>'released' OR charged_credits=0)
);
CREATE INDEX credit_active ON public.image_usage(project_id,artifact_id) WHERE state IN ('held','awaiting_cost');
CREATE UNIQUE INDEX credit_page_once ON public.image_usage(authorization_id,page_id) WHERE state <> 'released' OR delivered_at IS NOT NULL;
CREATE UNIQUE INDEX credit_provider_evidence ON public.image_usage(provider_job_id) WHERE provider_job_id IS NOT NULL;
CREATE INDEX credit_pending_cost ON public.image_usage(next_check_at) WHERE state='awaiting_cost';
CREATE INDEX credit_recent_deliveries ON public.image_usage(delivered_at DESC) WHERE delivered_at IS NOT NULL;
ALTER TABLE public.credit_accounts ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.credit_entries ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.credit_authorizations ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.image_usage ENABLE ROW LEVEL SECURITY;
REVOKE ALL ON public.credit_accounts,public.credit_entries,public.credit_authorizations,public.image_usage FROM PUBLIC,anon,authenticated;
-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN
 IF EXISTS (SELECT FROM public.credit_entries) THEN
   RAISE EXCEPTION 'Cannot discard credit history';
 END IF;
END $$;
-- +goose StatementEnd
DROP TABLE public.image_usage,public.credit_authorizations,public.credit_entries,public.credit_accounts;
