package billing

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"infocraft.local/api/internal/billing/sepay"
	"infocraft.local/api/internal/platform/httpapi"
)

type QRConfig struct {
	Bank, Account, WebhookSecret, Token string
}

type TransferDestination struct {
	Bank    string `json:"bank"`
	Account string `json:"account"`
}

var bankName = regexp.MustCompile(`^[A-Za-z0-9]{2,32}$`)
var accountNumber = regexp.MustCompile(`^[A-Za-z0-9]{3,32}$`)
var liveAPIToken = regexp.MustCompile(`^[A-Za-z0-9]{64}$`)

func (q QRConfig) ready() bool {
	return bankName.MatchString(q.Bank) && accountNumber.MatchString(q.Account) &&
		strings.TrimSpace(q.WebhookSecret) != "" && strings.TrimSpace(q.Token) != "" && q.WebhookSecret != q.Token
}

func (s *Service) acceptsTopups() bool {
	return s.cfg.TopupsEnabled && (s.cfg.Environment == "sandbox" || s.validQRConfig())
}

func (s *Service) validQRConfig() bool {
	q := s.cfg.QR
	if !q.ready() || (s.cfg.Environment == "production" && !liveAPIToken.MatchString(q.Token)) {
		return false
	}
	for _, secret := range []string{s.cfg.IPNSecret, s.cfg.SecretKey, string(s.cfg.QuoteKey)} {
		if q.WebhookSecret == secret || q.Token == secret {
			return false
		}
	}
	return true
}

// Webhook only brings forward verification. Never credit a wallet from the
// webhook body, even when its HMAC is authentic.
func (s *Service) Webhook(w http.ResponseWriter, r *http.Request) {
	now := s.now()
	timestamp := r.Header.Get("X-SePay-Timestamp")
	ts, err := strconv.ParseInt(timestamp, 10, 64)
	signature, hasPrefix := strings.CutPrefix(r.Header.Get("X-SePay-Signature"), "sha256=")
	if !s.validQRConfig() || !hasPrefix || len(r.Header.Values("X-SePay-Signature")) != 1 ||
		len(r.Header.Values("X-SePay-Timestamp")) != 1 || err != nil || ts < now.Unix()-300 || ts > now.Unix()+300 {
		httpapi.Error(w, 401, "invalid_webhook", "Invalid webhook.")
		return
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 64<<10))
	if err != nil {
		invalidPaymentRequest(w)
		return
	}
	mac := hmac.New(sha256.New, []byte(s.cfg.QR.WebhookSecret))
	mac.Write([]byte(timestamp + "."))
	mac.Write(data)
	if !hmac.Equal([]byte(signature), []byte(hex.EncodeToString(mac.Sum(nil)))) {
		httpapi.Error(w, 401, "invalid_webhook", "Invalid webhook.")
		return
	}
	var n struct {
		ID                                                  int64 `json:"id"`
		Gateway, AccountNumber, Code, Content, TransferType string
		TransferAmount                                      int64 `json:"transferAmount"`
	}
	if !sepay.ValidJSON(data) || json.Unmarshal(data, &n) != nil || n.ID <= 0 || n.TransferAmount <= 0 {
		invalidPaymentRequest(w)
		return
	}
	if code := sepay.TransferCode(n.Code, n.Content); n.TransferType == "in" && code != "" {
		// Persist the first delivery in the same update as the wake-up. A retry
		// must not bypass the bank API's backoff. Even a mismatched amount
		// should be reconciled so that it can be flagged for manual review.
		tag, err := s.pool.Exec(r.Context(), `UPDATE payment_orders SET qr_notified_at=$1,qr_notification_id=$2,
            next_check_at=CASE WHEN attempts=0 THEN LEAST(next_check_at,$1) ELSE next_check_at END
            WHERE environment=$3 AND merchant_id=$4 AND invoice_number=$5
              AND upper(qr_bank)=upper($6) AND qr_account=$7 AND qr_notification_id IS NULL
              AND status IN ('pending','expired') AND created_at+interval '24 hours'>$1`, now, n.ID, s.cfg.Environment, s.cfg.MerchantID, code, n.Gateway, n.AccountNumber)
		if err != nil {
			paymentUnavailable(w)
			return
		}
		if tag.RowsAffected() == 1 {
			s.wakePayments()
		}
	}
	httpapi.JSON(w, 200, map[string]bool{"success": true})
}
