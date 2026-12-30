package billing

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"infocraft.local/api/internal/billing/sepay"
	"infocraft.local/api/internal/platform/httpapi"
	"infocraft.local/api/internal/platform/identity"
)

func ValidatePaymentConfig(c PaymentConfig) error { return c.Validate() }

// BindPaymentEnvironment prevents admission and recovery against the wrong ledger.
func (s *Service) BindPaymentEnvironment(ctx context.Context) error {
	c := s.cfg.PaymentConfig
	if err := c.Validate(); err != nil {
		return err
	}
	if s.pool == nil {
		return errors.New("payment database unavailable")
	}
	_, err := s.pool.Exec(ctx, `INSERT INTO payment_merchant(environment,merchant_id)
        VALUES ($1,$2) ON CONFLICT(singleton) DO NOTHING`, c.Environment, c.MerchantID)
	if err != nil {
		return errors.New("cannot initialize payment merchant")
	}
	var ok bool
	err = s.pool.QueryRow(ctx, `SELECT environment=$1 AND merchant_id=$2 FROM payment_merchant WHERE singleton`, c.Environment, c.MerchantID).Scan(&ok)
	if err != nil || !ok {
		return errors.New("payment merchant or environment does not match database")
	}
	return nil
}

func (s *Service) PaymentRoutes(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(httpapi.RequireUser)
		r.Get("/billing/orders", s.listOrders)
		r.Get("/billing/orders/{id}", s.getOrder)
		r.Get("/billing/orders/{id}/events", s.orderEvents)
		r.Post("/billing/orders/{id}/refresh", s.refreshOrder)
		r.Post("/billing/orders", s.createOrder)
	})
}

func paymentUnavailable(w http.ResponseWriter) {
	httpapi.Error(w, 503, "billing_unavailable", "Unable to safely process this payment.")
}

func invalidPaymentRequest(w http.ResponseWriter) {
	httpapi.Error(w, 400, "invalid_request", "Invalid payment request.")
}

func paymentBody(w http.ResponseWriter, r *http.Request, max int64, dst any, allowUnknown bool) bool {
	typ, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if typ != "application/json" {
		invalidPaymentRequest(w)
		return false
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, max))
	var tooBig *http.MaxBytesError
	if errors.As(err, &tooBig) {
		httpapi.Error(w, 413, "payload_too_large", "Request too large.")
		return false
	}
	data = bytes.TrimSpace(data)
	if err != nil || !sepay.ValidJSON(data) {
		httpapi.Error(w, 400, "invalid_json", "Expected a single JSON object with unique keys.")
		return false
	}
	d := json.NewDecoder(bytes.NewReader(data))
	if !allowUnknown {
		d.DisallowUnknownFields()
	}
	if data[0] != '{' || d.Decode(dst) != nil {
		invalidPaymentRequest(w)
		return false
	}
	return true
}

type topupOrder struct {
	ServerTime time.Time            `json:"serverTime"`
	ID         pgtype.UUID          `json:"id"`
	Invoice    string               `json:"invoiceNumber"`
	Amount     int64                `json:"amountVnd"`
	Credits    int64                `json:"credits"`
	Status     string               `json:"status"`
	CreditedAt *time.Time           `json:"creditedAt"`
	CreatedAt  time.Time            `json:"createdAt"`
	ExpiresAt  time.Time            `json:"expiresAt"`
	Transfer   *TransferDestination `json:"transfer,omitempty"`
	customer   string
	origin     string
}

const orderFields = `id, invoice_number, amount_vnd, credits, status, credited_at, created_at, expires_at, customer_id, return_origin,
    COALESCE(qr_bank,''),COALESCE(qr_account,'')`

func scanOrder(row pgx.Row) (topupOrder, error) {
	var o topupOrder
	var dst TransferDestination
	err := row.Scan(&o.ID, &o.Invoice, &o.Amount, &o.Credits, &o.Status, &o.CreditedAt, &o.CreatedAt, &o.ExpiresAt, &o.customer, &o.origin, &dst.Bank, &dst.Account)
	if dst.Bank != "" && o.Status == "pending" {
		o.Transfer = &dst
	}
	o.CreatedAt, o.ExpiresAt = o.CreatedAt.UTC(), o.ExpiresAt.UTC()
	if o.CreditedAt != nil {
		v := o.CreditedAt.UTC()
		o.CreditedAt = &v
	}
	return o, err
}

func (s *Service) getOrder(w http.ResponseWriter, r *http.Request) {
	id, ok := httpapi.UUID(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	o, err := s.ownedOrder(r, id)
	if err != nil {
		orderError(w, err)
		return
	}
	o.ServerTime = s.now().UTC()
	httpapi.JSON(w, 200, o)
}

func (s *Service) ownedOrder(r *http.Request, id pgtype.UUID) (topupOrder, error) {
	owner, _ := identity.UserID(r.Context())
	return scanOrder(s.pool.QueryRow(r.Context(), `SELECT `+orderFields+` FROM payment_orders
        WHERE owner_id=$1 AND id=$2 AND environment=$3 AND merchant_id=$4`, owner, id, s.cfg.Environment, s.cfg.MerchantID))
}

func orderError(w http.ResponseWriter, err error) {
	if errors.Is(err, pgx.ErrNoRows) {
		httpapi.Error(w, 404, "not_found", "Order not found.")
		return
	}
	paymentUnavailable(w)
}

// A manual refresh schedules at most one early verification. Neither the
// browser nor polling GETs can mark a transfer as paid or skip API backoff.
func (s *Service) refreshOrder(w http.ResponseWriter, r *http.Request) {
	id, ok := httpapi.UUID(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	owner, _ := identity.UserID(r.Context())
	tag, err := s.pool.Exec(r.Context(), `UPDATE payment_orders SET next_check_at=$1
        WHERE owner_id=$2 AND id=$3 AND environment=$4 AND merchant_id=$5
          AND qr_bank IS NOT NULL AND status='pending' AND expires_at>$1
          AND next_check_at>$1 AND lease_id IS NULL AND attempts=0
          AND COALESCE(last_check_at,created_at)<=$1::timestamptz-interval '4 seconds'`,
		s.now(), owner, id, s.cfg.Environment, s.cfg.MerchantID)
	if err != nil {
		paymentUnavailable(w)
		return
	}
	if tag.RowsAffected() == 1 {
		s.wakePayments()
	}
	s.getOrder(w, r)
}

func paymentPage(w http.ResponseWriter, r *http.Request) (int32, int32, bool) {
	params, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		invalidPaymentRequest(w)
		return 0, 0, false
	}
	for k, v := range params {
		if (k != "limit" && k != "offset") || len(v) != 1 || v[0] == "" {
			invalidPaymentRequest(w)
			return 0, 0, false
		}
	}
	return httpapi.Pagination(w, r)
}

func (s *Service) listOrders(w http.ResponseWriter, r *http.Request) {
	limit, offset, ok := paymentPage(w, r)
	if !ok {
		return
	}
	owner, _ := identity.UserID(r.Context())
	rows, err := s.pool.Query(r.Context(), `SELECT `+orderFields+` FROM payment_orders
        WHERE owner_id=$1 AND environment=$2 AND merchant_id=$3
        ORDER BY created_at DESC,id DESC LIMIT $4 OFFSET $5`, owner, s.cfg.Environment, s.cfg.MerchantID, limit+1, offset)
	if err != nil {
		paymentUnavailable(w)
		return
	}
	defer rows.Close()
	items := []topupOrder{}
	for rows.Next() {
		o, err := scanOrder(rows)
		if err != nil {
			paymentUnavailable(w)
			return
		}
		o.ServerTime = s.now().UTC()
		items = append(items, o)
	}
	if rows.Err() != nil {
		paymentUnavailable(w)
		return
	}
	more := len(items) > int(limit)
	if more {
		items = items[:limit]
	}
	httpapi.JSON(w, 200, map[string]any{"items": items, "hasMore": more})
}

func (s *Service) createOrder(w http.ResponseWriter, r *http.Request) {
	var fields map[string]json.RawMessage
	if !paymentBody(w, r, httpapi.MaxBodyBytes, &fields, false) {
		return
	}
	var key string
	var amount int64
	if len(fields) != 2 || json.Unmarshal(fields["amountVnd"], &amount) != nil || amount <= 0 || amount > 1<<53-1 ||
		json.Unmarshal(fields["idempotencyKey"], &key) != nil {
		invalidPaymentRequest(w)
		return
	}
	k, ok := httpapi.UUID(w, key)
	if !ok {
		return
	}
	if !strings.EqualFold(key, k.String()) {
		invalidPaymentRequest(w)
		return
	}
	ctx := r.Context()
	owner, _ := identity.UserID(ctx)
	c := s.cfg.PaymentConfig
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		paymentUnavailable(w)
		return
	}
	defer tx.Rollback(ctx)
	lookup := func() (topupOrder, error) {
		return scanOrder(tx.QueryRow(ctx, `SELECT `+orderFields+` FROM payment_orders
            WHERE owner_id=$1 AND idempotency_key=$2 AND environment=$3 AND merchant_id=$4`, owner, k, c.Environment, c.MerchantID))
	}
	o, err := lookup()
	status := http.StatusOK
	if errors.Is(err, pgx.ErrNoRows) {
		if !s.acceptsTopups() {
			httpapi.Error(w, 503, "topups_disabled", "New top-ups are disabled.")
			return
		}
		if amount < c.MinTopupVND || amount > c.MaxTopupVND {
			invalidPaymentRequest(w)
			return
		}
		customer, errAccount := ensureAccount(ctx, tx, owner)
		if errAccount != nil {
			paymentUnavailable(w)
			return
		}
		now := s.now().UTC().Truncate(time.Microsecond)
		var bank, account string
		delay := 30 * time.Second
		code := make([]byte, 16)
		if s.cfg.QR.ready() {
			bank, account = s.cfg.QR.Bank, s.cfg.QR.Account
			code = code[:8]
			delay = 10 * time.Second
		}
		rand.Read(code)
		invoice := "IC" + strings.ToUpper(hex.EncodeToString(code))
		o, err = scanOrder(tx.QueryRow(ctx, `INSERT INTO payment_orders
            (owner_id,environment,merchant_id,customer_id,return_origin,idempotency_key,amount_vnd,credits,created_at,expires_at,next_check_at,invoice_number,qr_bank,qr_account)
            VALUES ($1,$2,$3,$4,$5,$6,$7,$7,$8,$9,$10,$11,NULLIF($12,''),NULLIF($13,''))
            ON CONFLICT(owner_id,idempotency_key) DO NOTHING RETURNING `+orderFields,
			owner, c.Environment, c.MerchantID, customer, c.ReturnOrigin, k, amount, now, now.Add(15*time.Minute), now.Add(delay), invoice, bank, account))
		if errors.Is(err, pgx.ErrNoRows) {
			o, err = lookup()
		} else {
			status = http.StatusCreated
		}
	}
	if err != nil {
		paymentUnavailable(w)
		return
	}
	if o.Amount != amount {
		httpapi.Error(w, 409, "idempotency_conflict", "Key belongs to a different top-up.")
		return
	}
	if tx.Commit(ctx) != nil {
		paymentUnavailable(w)
		return
	}
	var checkout *sepay.Form
	if o.Transfer == nil && o.Status == "pending" && s.now().Before(o.ExpiresAt) && c.TopupsEnabled {
		c.ReturnOrigin = o.origin
		form := c.Checkout(o.ID.String(), o.Invoice, o.customer, o.Amount)
		checkout = &form
	}
	o.ServerTime = s.now().UTC()
	httpapi.JSON(w, status, map[string]any{"order": o, "checkout": checkout})
}
