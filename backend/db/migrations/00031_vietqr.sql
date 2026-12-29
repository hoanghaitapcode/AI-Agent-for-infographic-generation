-- +goose Up
-- Keep the original destination for retries, even if the merchant changes banks.
-- NULL destinations belong to existing SePay Gateway orders.
ALTER TABLE public.payment_orders
    ADD COLUMN qr_bank text,
    ADD COLUMN qr_account text,
    ADD COLUMN qr_notified_at timestamptz,
    ADD COLUMN qr_notification_id bigint,
    ADD CONSTRAINT payment_order_destination CHECK (
        (qr_bank IS NULL AND qr_account IS NULL AND qr_notified_at IS NULL) OR
        (qr_bank IS NOT NULL AND qr_bank <> '' AND qr_account IS NOT NULL AND qr_account <> ''
         AND invoice_number ~ '^IC[A-F0-9]{16}$')
    ),
    ADD CONSTRAINT payment_order_notification CHECK (
        (qr_notification_id IS NULL) = (qr_notified_at IS NULL) AND qr_notification_id > 0
    );
CREATE UNIQUE INDEX payment_qr_notification ON public.payment_orders(environment, merchant_id, qr_notification_id)
    WHERE qr_notification_id IS NOT NULL;

-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT FROM public.payment_orders WHERE qr_bank IS NOT NULL) THEN
        RAISE EXCEPTION 'Cannot discard QR payment destinations';
    END IF;
END $$;
-- +goose StatementEnd
ALTER TABLE public.payment_orders DROP COLUMN qr_bank, DROP COLUMN qr_account,
    DROP COLUMN qr_notified_at, DROP COLUMN qr_notification_id;
