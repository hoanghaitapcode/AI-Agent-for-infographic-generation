package billing

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"infocraft.local/api/internal/billing/sepay"
)

// The due time in PostgreSQL survives lost signals, restarts and other replicas.
// A buffered hint wakes an idle worker only; it must never interrupt API backoff.
func (s *Service) wakePayments() {
	select {
	case s.paymentWake <- struct{}{}:
	default:
	}
}

func (s *Service) RunPayments(ctx context.Context) {
	s.runPayments(ctx, nil)
}

func (s *Service) runPayments(ctx context.Context, transport http.RoundTripper) {
	timer := time.NewTimer(0)
	defer timer.Stop()
	var wake <-chan struct{}
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		case <-wake:
		}
		processed, pause, err := s.checkNextPayment(ctx, transport)
		wake = nil
		if err != nil && ctx.Err() == nil {
			slog.ErrorContext(ctx, "payment reconciliation unavailable")
			pause = max(pause, 5*time.Second)
		} else if !processed {
			wake = s.paymentWake
			pause = max(pause, time.Second)
		}
		timer.Reset(pause)
	}
}

type paymentClaim struct {
	id, lease         pgtype.UUID
	invoice, customer string
	amount            int64
	transfer          sepay.Transfer
	notified          bool
}

func (s *Service) checkNextPayment(ctx context.Context, transport http.RoundTripper) (bool, time.Duration, error) {
	// A single statement commits the lease before any network calls. A crashed
	// worker relinquishes the order automatically after 30 seconds.
	var c paymentClaim
	now := s.now()
	err := s.pool.QueryRow(ctx, `WITH candidate AS (
            SELECT id FROM payment_orders
            WHERE environment=$1 AND merchant_id=$2 AND next_check_at<=$3
              AND (lease_until IS NULL OR lease_until<=$3)
            ORDER BY (qr_notified_at IS NOT NULL AND status IN ('pending','expired')) DESC,next_check_at,id FOR UPDATE SKIP LOCKED LIMIT 1
        )
        UPDATE payment_orders o SET lease_id=gen_random_uuid(),lease_until=$4
        FROM candidate WHERE o.id=candidate.id
        RETURNING o.id,lease_id,invoice_number,customer_id,amount_vnd,COALESCE(qr_bank,''),COALESCE(qr_account,''),created_at,expires_at,qr_notified_at IS NOT NULL`,
		s.cfg.Environment, s.cfg.MerchantID, now, now.Add(30*time.Second)).Scan(&c.id, &c.lease, &c.invoice, &c.customer, &c.amount, &c.transfer.Bank, &c.transfer.Account, &c.transfer.Created, &c.transfer.Expires, &c.notified)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, 0, nil
	}
	if err != nil {
		return false, 0, err
	}
	var v sepay.Verification
	pause := time.Duration(0)
	if c.transfer.Bank != "" {
		c.transfer.Amount, c.transfer.Code = c.amount, c.invoice
		v = c.transfer.Verify(ctx, transport, s.cfg.QR.Token)
		// SePay v2 permits three transaction requests per second.
		pause = 350 * time.Millisecond
	} else {
		v = s.cfg.PaymentConfig.Verify(ctx, transport, c.invoice, c.customer, c.amount)
	}
	observed := s.now()
	switch v.HTTPCode {
	case 400, 401, 403:
		slog.ErrorContext(ctx, "check SePay merchant configuration", "status", v.HTTPCode)
		pause = max(5*time.Minute, v.RetryAfter)
		v.RetryAfter = pause
	case 429:
		pause = max(5*time.Second, v.RetryAfter)
	}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error { return s.finishPayment(ctx, tx, c, v, observed) })
	if err == nil {
		// Wake subscribers only after the order and ledger transaction commits.
		s.events.notify(c.id)
	}
	return true, pause, err
}

type paymentState struct {
	owner, transaction pgtype.UUID
	status             string
	gatewayID          *string
	created, expires   time.Time
	failures           int
}

func (s *Service) finishPayment(ctx context.Context, tx pgx.Tx, c paymentClaim, v sepay.Verification, observed time.Time) error {
	var txn pgtype.UUID
	if v.TransactionID != "" {
		if err := txn.Scan(v.TransactionID); err != nil {
			return err
		}
		if err := lockProviderTransaction(ctx, tx, v.TransactionID); err != nil {
			return err
		}
	}
	var o paymentState
	var leaseUntil time.Time
	var notified *time.Time
	err := tx.QueryRow(ctx, `SELECT owner_id,transaction_id,status,provider_order_id,created_at,expires_at,attempts,lease_until,qr_notified_at
        FROM payment_orders WHERE id=$1 AND lease_id=$2 FOR UPDATE`, c.id, c.lease).Scan(&o.owner, &o.transaction, &o.status, &o.gatewayID, &o.created, &o.expires, &o.failures, &leaseUntil, &notified)
	if errors.Is(err, pgx.ErrNoRows) {
		// A newer worker or a reversal invalidated this lease.
		return nil
	}
	if err != nil {
		return err
	}
	now := s.now()
	if !now.Before(leaseUntil) {
		return nil
	}

	// The response may have raced a notification. Re-read the evidence only
	// after locking the order. Compare transaction.id, never transaction_id.
	var firstPaid *time.Time
	var conflict bool
	err = tx.QueryRow(ctx, `SELECT MIN(received_at) FILTER (WHERE notification_type='ORDER_PAID' AND order_id=$1),
        COALESCE(bool_or(review_reason IS NOT NULL OR notification_type='TRANSACTION_VOID'
            OR order_id IS DISTINCT FROM $1 OR ($2::uuid IS NOT NULL AND transaction_id<>$2)),false)
        OR count(*) FILTER (WHERE notification_type='ORDER_PAID')>1
        OR EXISTS(SELECT 1 FROM payment_orders WHERE transaction_id=$2 AND id<>$1)
        FROM payment_events WHERE order_id=$1 OR transaction_id=$2`, c.id, txn).Scan(&firstPaid, &conflict)
	if err != nil {
		return err
	}
	if conflict || (o.gatewayID != nil && v.OrderID != "" && *o.gatewayID != v.OrderID) ||
		(o.transaction.Valid && txn.Valid && txn != o.transaction) {
		return quarantinePayment(ctx, tx, c.id, "conflicting_evidence")
	}
	if c.transfer.Bank != "" {
		firstPaid = notified
	}
	timely := firstPaid != nil && firstPaid.Before(o.expires)
	deadline := o.created.Add(24 * time.Hour)
	status := o.status
	switch v.Status {
	case sepay.VerificationReview:
		return quarantinePayment(ctx, tx, c.id, v.Reason)
	case sepay.VerificationPaid:
		if o.gatewayID != nil && *o.gatewayID != v.OrderID {
			return quarantinePayment(ctx, tx, c.id, "order_id_mismatch")
		}
		if !o.transaction.Valid {
			// Transfer.Verify checked the bank timestamp against the original
			// payment window. A delayed lookup may recover an expired QR order.
			qr := c.transfer.Bank != ""
			eligible := status == "pending" || (qr && status == "expired")
			if !eligible || (!qr && !timely && !observed.Before(o.expires)) || observed.After(deadline) {
				return quarantinePayment(ctx, tx, c.id, "late_payment")
			}
			if err = grant(ctx, tx, o.owner, c.id, c.amount); err != nil {
				return err
			}
			status = "paid"
			o.transaction = txn
		}
	case sepay.VerificationCancelled:
		if firstPaid != nil || o.transaction.Valid {
			return quarantinePayment(ctx, tx, c.id, "conflicting_cancellation")
		}
		status = "cancelled"
	case sepay.VerificationPending, sepay.VerificationRetry:
		if status == "pending" || status == "expired" {
			// A delayed QR webhook says nothing about the bank transfer time.
			if firstPaid != nil && (!now.Before(deadline) || (c.transfer.Bank == "" && !timely)) {
				return quarantinePayment(ctx, tx, c.id, "unconfirmed_payment")
			}
			if !timely && !now.Before(o.expires) {
				status = "expired"
			}
		}
	default:
		return errors.New("unrecognized payment verification result")
	}

	var next *time.Time
	failures := 0
	result := v.Reason
	if v.Status == sepay.VerificationRetry {
		failures = o.failures + 1
		result = "gateway_" + strconv.Itoa(v.HTTPCode)
	}
	switch {
	case failures > 0 && !now.Before(deadline):
		// An outage alone is not evidence against a settled transfer.
		// Stop checking paid/cancelled orders without locking their wallets.
		if status == "pending" || status == "expired" {
			return quarantinePayment(ctx, tx, c.id, "verification_timeout")
		}
	case failures > 0:
		seconds := []time.Duration{5, 15, 30, 60, 120, 300}
		delay := max(v.RetryAfter, seconds[min(failures-1, len(seconds)-1)]*time.Second)
		at := now.Add(delay)
		if at.After(deadline) {
			at = deadline
		}
		next = &at
	case (status == "pending" || status == "expired") && notified != nil && now.Before(notified.Add(30*time.Second)):
		// Never let an empty response overwrite a wake-up received in flight.
		at := now
		if c.notified {
			at = now.Add(2 * time.Second)
		}
		if at.After(deadline) {
			at = deadline
		}
		next = &at
	case status == "pending":
		at := now.Add(time.Minute)
		if c.transfer.Bank != "" {
			at = now.Add(10 * time.Second)
		}
		if !now.Before(o.expires) {
			at = now.Add(5 * time.Minute)
		}
		if at.After(o.expires) && now.Before(o.expires) {
			at = o.expires
		}
		if at.After(deadline) {
			at = deadline
		}
		next = &at
	case now.Before(o.created.Add(time.Hour)):
		at := o.created.Add(time.Hour)
		next = &at
	case now.Before(deadline):
		next = &deadline
	}

	tag, err := tx.Exec(ctx, `UPDATE payment_orders SET status=$3,transaction_id=$4,
        credited_at=CASE WHEN $3='paid' THEN COALESCE(credited_at,$5) ELSE credited_at END,
        next_check_at=$6,lease_id=NULL,lease_until=NULL,attempts=$7,last_check_at=$5,last_result=$8,
        provider_order_id=COALESCE(provider_order_id,NULLIF($9,''))
        WHERE id=$1 AND lease_id=$2 AND lease_until>$10`, c.id, c.lease, status, o.transaction, now, next, failures, result, v.OrderID, s.now())
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return errors.New("payment lease lost")
	}
	return nil
}
