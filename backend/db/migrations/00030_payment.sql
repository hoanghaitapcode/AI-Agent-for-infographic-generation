-- +goose Up
-- A wallet database belongs to one SePay merchant in one environment.
CREATE TABLE public.payment_merchant (
    singleton boolean PRIMARY KEY DEFAULT true CHECK (singleton),
    environment text NOT NULL CHECK (environment IN ('sandbox','production')),
    merchant_id text NOT NULL CHECK (merchant_id <> ''),
    UNIQUE (environment, merchant_id)
);

CREATE TABLE public.payment_orders (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    owner_id uuid NOT NULL REFERENCES public.credit_accounts(owner_id),
    environment text NOT NULL,
    merchant_id text NOT NULL,
    customer_id text NOT NULL,
    return_origin text NOT NULL,
    invoice_number text NOT NULL DEFAULT ('IC'||upper(replace(gen_random_uuid()::text,'-',''))),
    idempotency_key uuid NOT NULL,
    amount_vnd bigint NOT NULL CHECK (amount_vnd BETWEEN 1 AND 9007199254740991),
    credits bigint NOT NULL CHECK (credits = amount_vnd),
    status text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','paid','review','cancelled','expired')),
    created_at timestamptz NOT NULL,
    expires_at timestamptz NOT NULL,
    credited_at timestamptz,
    provider_order_id text,
    transaction_id uuid,
    next_check_at timestamptz,
    lease_id uuid,
    lease_until timestamptz,
    attempts integer NOT NULL DEFAULT 0 CHECK (attempts >= 0),
    review_reason text,
    last_check_at timestamptz,
    last_result text,
    FOREIGN KEY (environment,merchant_id) REFERENCES public.payment_merchant(environment,merchant_id),
    UNIQUE (owner_id,idempotency_key),
    UNIQUE (environment,merchant_id,invoice_number),
    UNIQUE (environment,merchant_id,transaction_id),
    CHECK (expires_at = created_at + interval '15 minutes'),
    CHECK ((status = 'review') = (review_reason IS NOT NULL)),
    CHECK (status <> 'paid' OR credited_at IS NOT NULL),
    CHECK (credited_at IS NULL OR status IN ('paid','review')),
    CHECK ((transaction_id IS NULL) = (credited_at IS NULL)),
    CHECK ((lease_id IS NULL) = (lease_until IS NULL))
);
CREATE INDEX payment_due ON public.payment_orders(next_check_at,id) WHERE next_check_at IS NOT NULL;
CREATE INDEX payment_history ON public.payment_orders(owner_id,created_at DESC,id DESC);

CREATE TABLE public.payment_events (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    order_id uuid REFERENCES public.payment_orders(id),
    environment text NOT NULL,
    merchant_id text NOT NULL,
    invoice_number text NOT NULL,
    transaction_id uuid NOT NULL,
    notification_type text NOT NULL CHECK (notification_type IN ('ORDER_PAID','TRANSACTION_VOID')),
    received_at timestamptz NOT NULL,
    sent_at bigint NOT NULL,
    evidence jsonb NOT NULL,
    review_reason text,
    conflict_evidence jsonb,
    FOREIGN KEY (environment,merchant_id) REFERENCES public.payment_merchant(environment,merchant_id),
    UNIQUE (environment,merchant_id,notification_type,transaction_id),
    CHECK (order_id IS NOT NULL OR review_reason IS NOT NULL)
);
CREATE INDEX payment_events_order ON public.payment_events(order_id,received_at);
CREATE INDEX payment_events_transaction ON public.payment_events(transaction_id);

ALTER TABLE public.payment_merchant ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.payment_orders ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.payment_events ENABLE ROW LEVEL SECURITY;
REVOKE ALL ON TABLE public.payment_merchant, public.payment_orders, public.payment_events FROM PUBLIC, anon, authenticated;

-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT FROM public.payment_orders) OR EXISTS (SELECT FROM public.payment_events) THEN
        RAISE EXCEPTION 'Cannot drop payment records. Disable new top-ups instead.';
    END IF;
END $$;
-- +goose StatementEnd
DROP TABLE public.payment_events, public.payment_orders, public.payment_merchant;
