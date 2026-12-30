package billing

import (
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
)

func callback(s *Service, key, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest("POST", "/api/payments/sepay/ipn", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Secret-Key", key)
	w := httptest.NewRecorder()
	s.IPN(w, req)
	return w
}

func paymentNotification(invoice, txID string) string {
	return fmt.Sprintf(`{"notification_type":"ORDER_PAID","order":{"order_invoice_number":%q},"transaction":{"id":%q},"timestamp":1798448460,"customer":{},"extra":"ignored"}`, invoice, txID)
}

func TestPaymentIPNAuthenticationAndShape(t *testing.T) {
	s := testTopupService()
	valid := paymentNotification("IC123", paymentKey)
	for _, key := range []string{"", "incorrect", s.cfg.SecretKey} {
		if r := callback(s, key, valid); r.Code != 401 || strings.Contains(r.Body.String(), s.cfg.SecretKey) {
			t.Errorf("bad auth: %d", r.Code)
		}
	}
	for _, body := range []string{
		"{}",
		strings.Replace(valid, "ORDER_PAID", "not_allowed", 1),
		strings.Replace(valid, "IC123", "", 1),
		strings.Replace(valid, paymentKey, "invalid", 1),
		strings.Replace(valid, `"customer":{}`, `"customer":null`, 1),
		strings.Replace(valid, `"id":`, `"id":"other","id":`, 1),
		valid + "{}",
	} {
		if r := callback(s, s.cfg.IPNSecret, body); r.Code != 400 {
			t.Errorf("invalid IPN accepted: %d", r.Code)
		}
	}
	if r := callback(s, s.cfg.IPNSecret, strings.Repeat(" ", 65536)+valid); r.Code != 413 {
		t.Error("IPN too large")
	}
	if r := callback(s, s.cfg.IPNSecret, valid); r.Code != 503 {
		t.Error("acknowledged before durable storage")
	}
}
