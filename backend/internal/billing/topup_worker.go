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

const paymentLeaseDuration = 30 * time.Second

type paymentClaim struct {
	id, lease         pgtype.UUID
	invoice, customer string
	amount            int64
	transfer          sepay.Transfer
	notified          bool
}

func (s *Service) checkNextPayment(ctx context.Context, transport http.RoundTripper) (bool, time.Duration, error) {
	// A single statement commits the lease before any network calls. A crashed
	// worker relinquishes the order automatically when its lease expires.
	var claim paymentClaim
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
		s.cfg.Environment, s.cfg.MerchantID, now, now.Add(paymentLeaseDuration)).Scan(
		&claim.id, &claim.lease, &claim.invoice, &claim.customer, &claim.amount,
		&claim.transfer.Bank, &claim.transfer.Account, &claim.transfer.Created, &claim.transfer.Expires, &claim.notified,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, 0, nil
	}
	if err != nil {
		return false, 0, err
	}
	var verification sepay.Verification
	pause := time.Duration(0)
	if claim.transfer.Bank != "" {
		claim.transfer.Amount, claim.transfer.Code = claim.amount, claim.invoice
		verification = claim.transfer.Verify(ctx, transport, s.cfg.QR.Token)
		// SePay v2 permits three transaction requests per second.
		pause = 350 * time.Millisecond
	} else {
		verification = s.cfg.PaymentConfig.Verify(ctx, transport, claim.invoice, claim.customer, claim.amount)
	}
	observed := s.now()
	switch verification.HTTPCode {
	case 400, 401, 403:
		slog.ErrorContext(ctx, "check SePay merchant configuration", "status", verification.HTTPCode)
		pause = max(5*time.Minute, verification.RetryAfter)
		verification.RetryAfter = pause
	case 429:
		pause = max(5*time.Second, verification.RetryAfter)
	}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		return s.finishPayment(ctx, tx, claim, verification, observed)
	})
	if err == nil {
		// Wake subscribers only after the order and ledger transaction commits.
		s.events.notify(claim.id)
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

func (s *Service) finishPayment(ctx context.Context, tx pgx.Tx, claim paymentClaim, verification sepay.Verification, observed time.Time) error {
	var txn pgtype.UUID
	if verification.TransactionID != "" {
		if err := txn.Scan(verification.TransactionID); err != nil {
			return err
		}
		if err := lockProviderTransaction(ctx, tx, verification.TransactionID); err != nil {
			return err
		}
	}
	var order paymentState
	var leaseUntil time.Time
	var notified *time.Time
	err := tx.QueryRow(ctx, `SELECT owner_id,transaction_id,status,provider_order_id,created_at,expires_at,attempts,lease_until,qr_notified_at
        FROM payment_orders WHERE id=$1 AND lease_id=$2 FOR UPDATE`, claim.id, claim.lease).Scan(
		&order.owner, &order.transaction, &order.status, &order.gatewayID,
		&order.created, &order.expires, &order.failures, &leaseUntil, &notified,
	)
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
        FROM payment_events WHERE order_id=$1 OR transaction_id=$2`, claim.id, txn).Scan(&firstPaid, &conflict)
	if err != nil {
		return err
	}
	if conflict || (order.gatewayID != nil && verification.OrderID != "" && *order.gatewayID != verification.OrderID) ||
		(order.transaction.Valid && txn.Valid && txn != order.transaction) {
		return quarantinePayment(ctx, tx, claim.id, "conflicting_evidence")
	}
	if claim.transfer.Bank != "" {
		firstPaid = notified
	}
	deadline := order.created.Add(paymentVerificationWindow)
	if verification.Status == sepay.VerificationReview {
		return quarantinePayment(ctx, tx, claim.id, verification.Reason)
	}
	decision, err := paymentDecision(order, verification, claim.transfer.Bank != "", firstPaid, observed, now)
	if err != nil {
		return err
	}
	if decision.review != "" {
		return quarantinePayment(ctx, tx, claim.id, decision.review)
	}
	if decision.credit {
		if err = grant(ctx, tx, order.owner, claim.id, claim.amount); err != nil {
			return err
		}
		order.transaction = txn
	}
	status := decision.status

	failures := 0
	result := verification.Reason
	if verification.Status == sepay.VerificationRetry {
		failures = order.failures + 1
		result = "gateway_" + strconv.Itoa(verification.HTTPCode)
	}
	nextCheckAt, needsReview := nextPaymentCheck(now, deadline, paymentSchedule{
		status: status, created: order.created, expires: order.expires,
		qr: claim.transfer.Bank != "", notifiedAt: notified, notifiedAtClaim: claim.notified,
		failures: failures, retryAfter: verification.RetryAfter,
	})
	if needsReview {
		return quarantinePayment(ctx, tx, claim.id, "verification_timeout")
	}

	tag, err := tx.Exec(ctx, `UPDATE payment_orders SET status=$3,transaction_id=$4,
        credited_at=CASE WHEN $3='paid' THEN COALESCE(credited_at,$5) ELSE credited_at END,
        next_check_at=$6,lease_id=NULL,lease_until=NULL,attempts=$7,last_check_at=$5,last_result=$8,
        provider_order_id=COALESCE(provider_order_id,NULLIF($9,''))
        WHERE id=$1 AND lease_id=$2 AND lease_until>$10`,
		claim.id, claim.lease, status, order.transaction, now, nextCheckAt,
		failures, result, verification.OrderID, s.now(),
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return errors.New("payment lease lost")
	}
	return nil
}

type paymentAction struct {
	status string
	review string
	credit bool
}

// Decide from the locked order and its evidence before writing to the ledger.
func paymentDecision(order paymentState, verification sepay.Verification, qr bool, firstPaid *time.Time, observed, now time.Time) (paymentAction, error) {
	credit := false
	timely := firstPaid != nil && firstPaid.Before(order.expires)
	deadline := order.created.Add(paymentVerificationWindow)
	status := order.status
	switch verification.Status {
	case sepay.VerificationPaid:
		if order.gatewayID != nil && *order.gatewayID != verification.OrderID {
			return paymentAction{review: "order_id_mismatch"}, nil
		}
		if order.transaction.Valid {
			return paymentAction{status: status}, nil
		}
		// Transfer.Verify checked the bank timestamp against the original
		// payment window. A delayed lookup may recover an expired QR order.
		eligible := status == orderPending || (qr && status == orderExpired)
		if !eligible || (!qr && !timely && !observed.Before(order.expires)) || observed.After(deadline) {
			return paymentAction{review: "late_payment"}, nil
		}
		status = "paid"
		credit = true
	case sepay.VerificationCancelled:
		if firstPaid != nil || order.transaction.Valid {
			return paymentAction{review: "conflicting_cancellation"}, nil
		}
		status = "cancelled"
	case sepay.VerificationPending, sepay.VerificationRetry:
		if status != orderPending && status != orderExpired {
			return paymentAction{status: status}, nil
		}
		// A delayed QR webhook says nothing about the bank transfer time.
		if firstPaid != nil && (!now.Before(deadline) || (!qr && !timely)) {
			return paymentAction{review: "unconfirmed_payment"}, nil
		}
		if !timely && !now.Before(order.expires) {
			status = orderExpired
		}
	default:
		return paymentAction{}, errors.New("unrecognized payment verification result")
	}
	return paymentAction{status: status, credit: credit}, nil
}
