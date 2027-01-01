package sepay

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

const (
	statusApproved     = "APPROVED"
	bankTransfer       = "BANK_TRANSFER"
	currencyVND        = "VND"
	gatewayUnavailable = "gateway_unavailable"
)

// Keep only the identifiers and settlement evidence needed for reconciliation.
type Order struct {
	Invoice  string `json:"order_invoice_number"`
	OrderID  string `json:"order_id,omitempty"`
	Status   string `json:"order_status,omitempty"`
	Currency string `json:"order_currency,omitempty"`
	Amount   string `json:"order_amount,omitempty"`
}
type Transaction struct {
	ID       string `json:"id"`
	Method   string `json:"payment_method,omitempty"`
	Type     string `json:"transaction_type,omitempty"`
	Status   string `json:"transaction_status,omitempty"`
	Currency string `json:"transaction_currency,omitempty"`
	Amount   string `json:"transaction_amount,omitempty"`
}

func (x Transaction) UUID() (pgtype.UUID, bool) {
	var id pgtype.UUID
	ok := len(x.ID) == 36 && id.Scan(x.ID) == nil && id.Bytes != [16]byte{} && strings.EqualFold(x.ID, id.String())
	return id, ok
}

// NormalizeAmount makes equivalent IPN deliveries comparable. Preserve invalid
// input for quarantine. Never round a fractional dong or use floats.
func NormalizeAmount(s string) string {
	whole, frac, decimal := strings.Cut(s, ".")
	if whole == "" || (decimal && (frac == "" || strings.Trim(frac, "0") != "")) {
		return s
	}
	for _, r := range whole {
		if r < '0' || r > '9' {
			return s
		}
	}
	if value := strings.TrimLeft(whole, "0"); value != "" {
		return value
	}
	return "0"
}

func money(s string, amount int64) bool {
	return amount > 0 && NormalizeAmount(s) == strconv.FormatInt(amount, 10)
}

func (o Order) matches(amount int64) bool {
	return o.Currency == currencyVND && money(o.Amount, amount)
}
func (x Transaction) matches(amount int64) bool {
	return x.Method == bankTransfer && x.Type == "PAYMENT" && x.Status == statusApproved && x.Currency == currencyVND && money(x.Amount, amount)
}

// ConsistentIPN checks optional IPN fields. Only the independent REST response
// is allowed to supply missing financial evidence.
func ConsistentIPN(o Order, x Transaction, amount int64) bool {
	return (o.Status == "" || o.Status == "CAPTURED") && (o.Currency == "" || o.Currency == currencyVND) &&
		(o.Amount == "" || money(o.Amount, amount)) && (x.Method == "" || x.Method == bankTransfer) &&
		(x.Type == "" || x.Type == "PAYMENT") && (x.Status == "" || x.Status == statusApproved) &&
		(x.Currency == "" || x.Currency == currencyVND) && (x.Amount == "" || money(x.Amount, amount))
}

// Both lookup methods report these outcomes in Verification.Status.
// The worker separately decides which order status to persist.
const (
	VerificationPending   = "pending"
	VerificationPaid      = "paid"
	VerificationCancelled = "cancelled"
	VerificationReview    = "review"
	VerificationRetry     = "retry"
)

type Verification struct {
	Status, Reason, OrderID, TransactionID string
	HTTPCode                               int
	RetryAfter                             time.Duration
}

func (c Config) Verify(ctx context.Context, transport http.RoundTripper, invoice, customer string, amount int64) Verification {
	v := Verification{Status: VerificationRetry, Reason: gatewayUnavailable}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.endpoint("pgapi")+"order/detail/"+url.PathEscape(invoice), nil)
	if err != nil {
		return v
	}
	req.SetBasicAuth(c.MerchantID, c.SecretKey)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	v, data := fetchVerification(req, transport)
	if v.HTTPCode == 404 {
		v.Status, v.Reason = VerificationPending, "not_found"
	}
	if v.HTTPCode != 200 || data == nil {
		return v
	}
	var result struct {
		Data struct {
			Order
			Merchant     string        `json:"merchant"`
			MerchantID   string        `json:"merchant_id"`
			CustomerID   string        `json:"customer_id"`
			Transactions []Transaction `json:"transactions"`
		} `json:"data"`
	}
	v.Status, v.Reason = VerificationReview, "invalid_detail"
	if len(data) > 1<<20 || !ValidJSON(data) || json.Unmarshal(data, &result) != nil {
		return v
	}
	o := result.Data
	if o.Invoice != invoice || o.Transactions == nil || (o.CustomerID != "" && o.CustomerID != customer) ||
		(o.Merchant != "" && o.Merchant != c.MerchantID) || (o.MerchantID != "" && o.MerchantID != c.MerchantID) ||
		(o.Amount != "" && !money(o.Amount, amount)) || (o.Currency != "" && o.Currency != currencyVND) {
		v.Reason = "order_mismatch"
		return v
	}
	v.OrderID = o.OrderID
	approved := 0
	for _, x := range o.Transactions {
		if x.Status == "VOIDED" || x.Type == "VOID" || x.Type == "REFUND" {
			v.Reason = "reversal"
			return v
		}
		if x.Status != statusApproved {
			continue
		}
		approved++
		id, ok := x.UUID()
		if !ok || !x.matches(amount) {
			v.Reason = "transaction_mismatch"
			return v
		}
		v.TransactionID = id.String()
	}
	switch {
	case o.Status == "AUTHENTICATION_NOT_NEEDED" && approved == 0:
		v.Status, v.Reason = VerificationPending, "pending"
	case o.Status == "CANCELLED" && approved == 0:
		v.Status, v.Reason = VerificationCancelled, "cancelled"
	case o.Status == "CAPTURED" && approved == 1 && o.matches(amount):
		v.Status, v.Reason = VerificationPaid, "captured"
	default:
		v.Reason = "conflicting_evidence"
	}
	return v
}

func fetchVerification(req *http.Request, transport http.RoundTripper) (Verification, []byte) {
	v := Verification{Status: VerificationRetry, Reason: gatewayUnavailable}
	client := http.Client{
		Timeout: 5 * time.Second, Transport: transport,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	resp, err := client.Do(req)
	if err != nil {
		return v, nil
	}
	defer resp.Body.Close()
	v.HTTPCode = resp.StatusCode
	retry := resp.Header.Get("Retry-After")
	if seconds, err := strconv.ParseUint(retry, 10, 31); err == nil {
		v.RetryAfter = time.Duration(seconds) * time.Second
	} else if ts, err := http.ParseTime(retry); err == nil {
		v.RetryAfter = max(0, time.Until(ts))
	}
	if v.HTTPCode != 200 {
		return v, nil
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20+1))
	if err != nil {
		return v, nil
	}
	return v, data
}
