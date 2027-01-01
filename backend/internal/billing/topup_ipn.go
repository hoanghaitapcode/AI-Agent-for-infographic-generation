package billing

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"infocraft.local/api/internal/billing/sepay"
	"infocraft.local/api/internal/platform/httpapi"
)

type paymentNotice struct {
	Timestamp   int64             `json:"timestamp"`
	Type        string            `json:"notification_type"`
	Order       sepay.Order       `json:"order"`
	Transaction sepay.Transaction `json:"transaction"`
	Customer    *struct {
		ID string `json:"customer_id"`
	} `json:"customer"`
}

// IPN authenticates and persists notifications. Only independent REST
// verification by a worker can cause a credit.
func (s *Service) IPN(w http.ResponseWriter, r *http.Request) {
	keys := r.Header.Values("X-Secret-Key")
	expected := sha256.Sum256([]byte(s.cfg.IPNSecret))
	got := sha256.Sum256([]byte(r.Header.Get("X-Secret-Key")))
	if s.cfg.IPNSecret == "" || len(keys) != 1 || subtle.ConstantTimeCompare(expected[:], got[:]) != 1 {
		httpapi.Error(w, 401, "invalid_ipn_secret", "IPN authentication failed.")
		return
	}
	var n paymentNotice
	if !paymentBody(w, r, 64<<10, &n, true) {
		return
	}
	id, ok := n.Transaction.UUID()
	if !ok || n.Timestamp <= 0 || n.Timestamp > maxSafe || (n.Type != "ORDER_PAID" && n.Type != "TRANSACTION_VOID") ||
		n.Customer == nil || strings.TrimSpace(n.Order.Invoice) == "" || len(n.Order.Invoice) > 256 {
		invalidPaymentRequest(w)
		return
	}
	n.Transaction.ID = id.String()
	n.Order.Amount = sepay.NormalizeAmount(n.Order.Amount)
	n.Transaction.Amount = sepay.NormalizeAmount(n.Transaction.Amount)
	if s.pool == nil || s.recordNotification(r.Context(), n, id) != nil {
		paymentUnavailable(w)
		return
	}
	httpapi.JSON(w, 200, map[string]bool{"success": true})
}

// Both worker and IPN lock the transaction reference before order rows. This
// serializes notifications, duplicate payments and competing grants across orders.
func lockProviderTransaction(ctx context.Context, tx pgx.Tx, transaction string) error {
	_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1::text, 7318))`, transaction)
	return err
}

func (s *Service) recordNotification(ctx context.Context, n paymentNotice, id pgtype.UUID) error {
	received := s.now().UTC()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err = lockProviderTransaction(ctx, tx, id.String()); err != nil {
		return err
	}

	// Re-read under lock. A void or another invoice claiming this payment
	// quarantines both affected orders, including an already credited one.
	rows, err := tx.Query(ctx, `SELECT id,invoice_number,customer_id,amount_vnd,status,
            expires_at,provider_order_id,transaction_id
        FROM payment_orders WHERE environment=$1 AND merchant_id=$2 AND qr_bank IS NULL
        AND (invoice_number=$3 OR transaction_id=$4 OR id IN (
            SELECT order_id FROM payment_events WHERE transaction_id=$4))
        ORDER BY id FOR NO KEY UPDATE`, s.cfg.Environment, s.cfg.MerchantID, n.Order.Invoice, id)
	if err != nil {
		return err
	}
	type target struct {
		id                pgtype.UUID
		invoice, customer string
		amount            int64
		status            string
		expires           time.Time
		gatewayID         *string
		transaction       pgtype.UUID
	}
	orders, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (target, error) {
		var o target
		err := row.Scan(&o.id, &o.invoice, &o.customer, &o.amount, &o.status, &o.expires, &o.gatewayID, &o.transaction)
		return o, err
	})
	if err != nil {
		return err
	}
	// Only store the reconciliation fields. A retry's send timestamp never
	// changes the first receipt time or creates another event.
	evidence, _ := json.Marshal(struct {
		Order       sepay.Order       `json:"order"`
		Transaction sepay.Transaction `json:"transaction"`
		CustomerID  string            `json:"customerId,omitempty"`
	}{n.Order, n.Transaction, n.Customer.ID})
	var conflict bool
	err = tx.QueryRow(ctx, `WITH target AS (
            SELECT id FROM payment_orders WHERE environment=$1 AND merchant_id=$2 AND invoice_number=$3 AND qr_bank IS NULL
        )
        INSERT INTO payment_events AS e
            (environment,merchant_id,invoice_number,order_id,transaction_id,notification_type,received_at,sent_at,evidence,review_reason)
        VALUES ($1,$2,$3,(SELECT id FROM target),$4,$5,$6,$7,$8,
            CASE WHEN NOT EXISTS (SELECT 1 FROM target) THEN 'unknown_invoice' END)
        ON CONFLICT (environment,merchant_id,notification_type,transaction_id) DO UPDATE SET
            review_reason='notification_conflict', conflict_evidence=EXCLUDED.evidence
            WHERE e.evidence<>EXCLUDED.evidence
        RETURNING conflict_evidence IS NOT NULL`, s.cfg.Environment, s.cfg.MerchantID, n.Order.Invoice, id, n.Type, received, n.Timestamp, evidence).Scan(&conflict)
	if errors.Is(err, pgx.ErrNoRows) {
		// An identical redelivery must not reset the worker's backoff.
		return tx.Commit(ctx)
	}
	if err != nil {
		return err
	}

	for _, o := range orders {
		reason := ""
		switch {
		case n.Type == "TRANSACTION_VOID":
			reason = "reversal"
		case conflict || len(orders) != 1 || o.invoice != n.Order.Invoice || (o.transaction.Valid && id != o.transaction):
			reason = "notification_conflict"
		case !sepay.ConsistentIPN(n.Order, n.Transaction, o.amount) ||
			(n.Customer.ID != "" && o.customer != n.Customer.ID) ||
			(o.gatewayID != nil && n.Order.OrderID != "" && *o.gatewayID != n.Order.OrderID):
			reason = "notification_mismatch"
		case o.status == "paid" || o.status == "review":
			continue
		case o.status == "cancelled" || o.status == orderExpired || !received.Before(o.expires):
			reason = "late_payment"
		}
		if reason != "" {
			if err = quarantinePayment(ctx, tx, o.id, reason); err != nil {
				return err
			}
			_, err = tx.Exec(ctx, `UPDATE payment_events SET review_reason=COALESCE(review_reason,$1)
                WHERE transaction_id=$2 AND notification_type=$3`, reason, id, n.Type)
		} else {
			_, err = tx.Exec(ctx, `UPDATE payment_orders SET
                provider_order_id=COALESCE(provider_order_id,NULLIF($2,'')),
                next_check_at=LEAST(next_check_at,$3)
                WHERE id=$1 AND status='pending'`, o.id, n.Order.OrderID, received)
		}
		if err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func quarantinePayment(ctx context.Context, tx pgx.Tx, id pgtype.UUID, reason string) error {
	var owner pgtype.UUID
	var credited bool
	err := tx.QueryRow(ctx, `UPDATE payment_orders SET status='review', review_reason=$2,
            next_check_at=NULL,lease_id=NULL,lease_until=NULL
            WHERE id=$1 RETURNING owner_id,credited_at IS NOT NULL`, id, reason).Scan(&owner, &credited)
	if err == nil && credited {
		_, err = tx.Exec(ctx, `UPDATE credit_accounts SET spending_locked=true,updated_at=now() WHERE owner_id=$1`, owner)
	}
	return err
}
