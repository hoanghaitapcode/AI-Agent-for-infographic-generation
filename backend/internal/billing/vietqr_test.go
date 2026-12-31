package billing

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"infocraft.local/api/internal/testutil"
)

func TestProductionNeverFallsBackToGatewayForNewOrders(t *testing.T) {
	s := testTopupService()
	s.cfg.Environment = "production"
	if s.Capabilities().TopupsEnabled {
		t.Fatal("no destination")
	}
	s.cfg.QR = QRConfig{Bank: "ACB", Account: "00123456", WebhookSecret: s.cfg.IPNSecret, Token: strings.Repeat("A", 64)}
	if s.Capabilities().TopupsEnabled {
		t.Fatal("reused gateway secret")
	}
	s.cfg.QR.WebhookSecret = "separate-hook-secret"
	if !s.Capabilities().TopupsEnabled {
		t.Fatal("valid destination disabled")
	}
	s.cfg.QR.Token = "placeholder"
	if s.Capabilities().TopupsEnabled {
		t.Fatal("invalid API token")
	}
}

func TestQRWebhookSchedulesOnlyVerifiedMoney(t *testing.T) {
	for _, tc := range []struct {
		name   string
		amount int
		want   string
		noCode bool
	}{
		{"verified", 37500, "paid", false}, {"wrong amount", 37501, "review", false},
		{"signed notification with empty code", 37500, "paid", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, owner := paymentFixture(t)
			s.cfg.QR = QRConfig{Bank: "ACB", Account: "00123456", WebhookSecret: "fixture-webhook", Token: "fixture-token"}
			now := time.Date(2026, 1, 2, 3, 4, 0, 0, time.UTC)
			s.now = func() time.Time { return now }
			r := paymentCall(s, owner, "POST", paymentEndpoint, paymentRequest)
			var res struct {
				Order struct{ ID, InvoiceNumber string }
			}
			if r.Code != 201 || json.Unmarshal(r.Body.Bytes(), &res) != nil {
				t.Fatal(r.Code, r.Body.String())
			}
			code := res.Order.InvoiceNumber
			now = now.Add(time.Second)
			notify := func(ts int64, secret, account string) int {
				body := fmt.Sprintf(`{"id":92704,"gateway":"ACB","accountNumber":%q,"code":%q,"transferType":"in","transferAmount":37500}`, account, code)
				if tc.noCode {
					body = strings.Replace(body, `"code":"`+code+`"`, `"code":null,"content":"CK. `+code+` - nap tien"`, 1)
				}
				req := httptest.NewRequest("POST", "/api/payments/sepay/webhook", strings.NewReader(body))
				req.Header.Set("Content-Type", "application/json")
				req.Header.Set("X-SePay-Timestamp", fmt.Sprint(ts))
				m := hmac.New(sha256.New, []byte(secret))
				fmt.Fprintf(m, "%d.%s", ts, body)
				req.Header.Set("X-SePay-Signature", fmt.Sprintf("sha256=%x", m.Sum(nil)))
				w := httptest.NewRecorder()
				s.Webhook(w, req)
				return w.Code
			}
			secret := s.cfg.QR.WebhookSecret
			if notify(now.Unix(), "invalid", "00123456") != 401 || notify(now.Unix()-301, secret, "00123456") != 401 ||
				notify(now.Unix(), secret, "00345678") != 200 {
				t.Fatal("invalid webhook response")
			}
			api := bankAPI{transferGateway{body: `{"status":"success","data":[]}`}, t, code}
			check := func(want bool) {
				t.Helper()
				if ok, _, err := s.checkNextPayment(t.Context(), api); err != nil || ok != want {
					t.Fatal(ok, err)
				}
			}
			check(false)
			deliver := func() {
				if got := notify(now.Unix(), secret, "00123456"); got != 200 {
					t.Fatal(got)
				}
			}
			deliver()
			check(true)
			deliver()
			check(false)
			order := func(want string) {
				t.Helper()
				w := paymentCall(s, owner, "GET", paymentEndpoint+"/"+res.Order.ID, "")
				if !strings.Contains(w.Body.String(), `"status":"`+want+`"`) {
					t.Fatal(w.Body.String())
				}
			}
			order("pending")
			api.body = fmt.Sprintf(`{"status":"success","data":[{"id":"f9407819-bb07-4dcb-a544-4e38f52a89ef","transaction_date":"2026-01-02 10:04:01","account_number":"00123456","transfer_type":"in","amount_in":%d,"amount_out":0,"code":%q,"bank_brand_name":"ACB"}]}`, tc.amount, code)
			if tc.noCode {
				api.body = strings.Replace(api.body, `"code":"`+code+`"`, `"code":null,"transaction_content":"CK. `+code+` - nap tien"`, 1)
			}
			now = now.Add(2 * time.Second)
			check(true)
			order(tc.want)
			deliver()
			check(false)
			order(tc.want)
		})
	}
}

func TestQRManualCheckRespectsOwnershipAndCooldown(t *testing.T) {
	s, owner := paymentFixture(t)
	s.cfg.QR = QRConfig{Bank: "ACB", Account: "00123456", WebhookSecret: "fixture-webhook", Token: "fixture-token"}
	now := time.Now()
	s.now = func() time.Time { return now }
	var res struct {
		Order struct{ ID, InvoiceNumber string }
	}
	r := paymentCall(s, owner, "POST", paymentEndpoint, paymentRequest)
	if r.Code != 201 || json.Unmarshal(r.Body.Bytes(), &res) != nil {
		t.Fatal(r.Code)
	}
	api := bankAPI{transferGateway{body: `{"status":"success","data":[]}`}, t, res.Order.InvoiceNumber}
	now = now.Add(4 * time.Second)
	path := paymentEndpoint + "/" + res.Order.ID + "/refresh"
	if w := paymentCall(s, testutil.Owner(t, s.pool), "POST", path, ""); w.Code != 404 {
		t.Fatal(w.Code)
	}
	if ok, _, err := s.checkNextPayment(t.Context(), api); ok || err != nil {
		t.Fatal("another user scheduled a check")
	}
	for _, want := range []bool{true, false} {
		w := paymentCall(s, owner, "POST", path, "")
		if w.Code != 200 || !strings.Contains(w.Body.String(), `"status":"pending"`) {
			t.Fatal(w.Code, w.Body.String())
		}
		if ok, _, err := s.checkNextPayment(t.Context(), api); ok != want || err != nil {
			t.Fatal(ok, err)
		}
	}
}

func TestVietQROrderKeepsOriginalDestination(t *testing.T) {
	s, owner := paymentFixture(t)
	s.cfg.QR = QRConfig{Bank: "ACB", Account: "00123456", WebhookSecret: "fixture-webhook", Token: "fixture-token"}
	r := paymentCall(s, owner, "POST", paymentEndpoint, paymentRequest)
	var result struct {
		Order struct {
			ID, InvoiceNumber string
			Transfer          struct{ Bank, Account string }
		}
	}
	if r.Code != 201 || json.Unmarshal(r.Body.Bytes(), &result) != nil ||
		!regexp.MustCompile(`^IC[A-F0-9]{16}$`).MatchString(result.Order.InvoiceNumber) ||
		result.Order.Transfer.Account != "00123456" || result.Order.Transfer.Bank != "ACB" ||
		!strings.Contains(r.Body.String(), `"checkout":null`) || strings.Contains(r.Body.String(), "fixture-") {
		t.Fatal(r.Code, r.Body.String())
	}
	s.cfg.QR.Account = "00222222"
	for _, w := range []string{
		paymentCall(s, owner, "GET", paymentEndpoint+"/"+result.Order.ID, "").Body.String(),
		paymentCall(s, owner, "POST", paymentEndpoint, paymentRequest).Body.String(),
	} {
		if !strings.Contains(w, result.Order.InvoiceNumber) || !strings.Contains(w, `"account":"00123456"`) || strings.Contains(w, "checkout/init") {
			t.Fatal(w)
		}
	}
}

type bankAPI struct {
	transferGateway
	t    *testing.T
	code string
}

func (api bankAPI) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Scheme != "https" || r.URL.Host != "userapi.sepay.vn" || r.URL.Path != "/v2/transactions" ||
		r.URL.Query().Get("q") != api.code || r.Header.Get("Authorization") != "Bearer fixture-token" {
		api.t.Fatal("expected SePay transaction lookup, not hosted checkout")
	}
	return api.transferGateway.RoundTrip(r)
}

func TestQRRecoveryWithoutWebhook(t *testing.T) {
	s, owner := paymentFixture(t)
	s.cfg.QR = QRConfig{Bank: "ACB", Account: "00123456", WebhookSecret: "fixture-webhook", Token: "fixture-token"}
	now := time.Date(2026, 1, 2, 3, 4, 0, 0, time.UTC)
	s.now = func() time.Time { return now }
	r := paymentCall(s, owner, "POST", paymentEndpoint, paymentRequest)
	var res struct {
		Order struct{ ID, InvoiceNumber string }
	}
	if r.Code != 201 || json.Unmarshal(r.Body.Bytes(), &res) != nil {
		t.Fatal(r.Code, r.Body.String())
	}
	code := res.Order.InvoiceNumber
	api := bankAPI{transferGateway{body: `{"status":"success","data":[]}`}, t, code}
	now = now.Add(10 * time.Second)
	if ok, _, err := s.checkNextPayment(t.Context(), api); err != nil || !ok {
		t.Fatal(ok, err)
	}
	api.body = fmt.Sprintf(`{"status":"success","data":[{"id":"f9407819-bb07-4dcb-a544-4e38f52a89ef","transaction_date":"2026-01-02 10:04:15","account_number":"00123456","transfer_type":"in","amount_in":37500,"amount_out":0,"code":%q,"bank_brand_name":"ACB"}]}`, code)
	now = now.Add(10 * time.Second)
	if ok, _, err := s.checkNextPayment(t.Context(), api); err != nil || !ok {
		t.Fatal(ok, err)
	}
	w := paymentCall(s, owner, "GET", paymentEndpoint+"/"+res.Order.ID, "")
	if !strings.Contains(w.Body.String(), `"status":"paid"`) || strings.Contains(w.Body.String(), `"transfer"`) {
		t.Fatal(w.Body.String())
	}
}

func qrFixture(t *testing.T) (*Service, pgtype.UUID, topupOrder, *time.Time, bankAPI) {
	t.Helper()
	s, owner := paymentFixture(t)
	s.cfg.QR = QRConfig{Bank: "ACB", Account: "00123456", WebhookSecret: "fixture-webhook", Token: "fixture-token"}
	now := time.Date(2026, 1, 2, 3, 4, 0, 0, time.UTC)
	s.now = func() time.Time { return now }
	r := paymentCall(s, owner, "POST", paymentEndpoint, paymentRequest)
	var res struct{ Order topupOrder }
	if r.Code != 201 || json.Unmarshal(r.Body.Bytes(), &res) != nil || res.Order.Transfer == nil {
		t.Fatal(r.Code, r.Body.String())
	}
	api := bankAPI{transferGateway{body: `{"status":"success","data":[]}`}, t, res.Order.Invoice}
	return s, owner, res.Order, &now, api
}

func bankReceipt(code, at string) string {
	return fmt.Sprintf(`{"status":"success","data":[{"id":"f9407819-bb07-4dcb-a544-4e38f52a89ef","transaction_date":%q,"account_number":"00123456","transfer_type":"in","amount_in":37500,"amount_out":0,"code":%q,"bank_brand_name":"ACB"}]}`, at, code)
}

func checkQR(t *testing.T, s *Service, api bankAPI, want bool) {
	t.Helper()
	if ok, _, err := s.checkNextPayment(t.Context(), api); err != nil || ok != want {
		t.Fatalf("processed=%v want=%v err=%v", ok, want, err)
	}
}

func TestQRDelayedSettlement(t *testing.T) {
	for _, tc := range []struct {
		at, status string
		grants     int
	}{
		{"2026-01-02 10:18:55", "paid", 1},
		{"2026-01-02 10:19:00", "review", 0},
	} {
		s, _, o, now, api := qrFixture(t)
		*now = o.ExpiresAt
		checkQR(t, s, api, true)
		var status string
		if err := s.pool.QueryRow(t.Context(), "SELECT status FROM payment_orders WHERE id=$1", o.ID).Scan(&status); err != nil || status != "expired" {
			t.Fatal(status, err)
		}
		api.body = bankReceipt(o.Invoice, tc.at)
		*now = o.CreatedAt.Add(time.Hour)
		checkQR(t, s, api, true)
		*now = o.CreatedAt.Add(24 * time.Hour)
		checkQR(t, s, api, tc.grants == 1)
		var grants int
		if err := s.pool.QueryRow(t.Context(), `SELECT status,(SELECT count(*) FROM credit_entries WHERE order_id=$1 AND kind='grant') FROM payment_orders WHERE id=$1`, o.ID).Scan(&status, &grants); err != nil || status != tc.status || grants != tc.grants {
			t.Errorf("transfer %s: %s, %d grants, %v", tc.at, status, grants, err)
		}
	}
}

func TestQRVerificationDeadline(t *testing.T) {
	s, _, o, now, api := qrFixture(t)
	api.body = "" // bank API unavailable
	deadline := o.CreatedAt.Add(24 * time.Hour)
	read := func(status string, at *time.Time) {
		t.Helper()
		var got string
		var next *time.Time
		if err := s.pool.QueryRow(t.Context(), "SELECT status,next_check_at FROM payment_orders WHERE id=$1", o.ID).Scan(&got, &next); err != nil || got != status || (next == nil) != (at == nil) || (next != nil && !next.Equal(*at)) {
			t.Errorf("got %s %v err=%v, want %s %v", got, next, err, status, at)
		}
	}
	*now = o.ExpiresAt
	checkQR(t, s, api, true)
	firstRetry := now.Add(5 * time.Second)
	read("expired", &firstRetry)
	*now = deadline.Add(-time.Second)
	checkQR(t, s, api, true)
	read("expired", &deadline)
	*now = deadline.Add(time.Minute)
	checkQR(t, s, api, true)
	read("review", nil)
	*now = deadline.Add(time.Hour)
	checkQR(t, s, api, false)
}

func notifyQR(t *testing.T, s *Service, o topupOrder) {
	t.Helper()
	ts := s.now().Unix()
	body := fmt.Sprintf(`{"id":92704,"gateway":"ACB","accountNumber":"00123456","code":%q,"transferType":"in","transferAmount":37500}`, o.Invoice)
	req := httptest.NewRequest(http.MethodPost, "/api/payments/sepay/webhook", strings.NewReader(body))
	req.Header.Set("X-SePay-Timestamp", fmt.Sprint(ts))
	mac := hmac.New(sha256.New, []byte(s.cfg.QR.WebhookSecret))
	fmt.Fprintf(mac, "%d.%s", ts, body)
	req.Header.Set("X-SePay-Signature", fmt.Sprintf("sha256=%x", mac.Sum(nil)))
	w := httptest.NewRecorder()
	s.Webhook(w, req)
	if w.Code != 200 {
		t.Fatal(w.Code)
	}
}

func TestQRFirstWebhookPreservesBackoff(t *testing.T) {
	s, _, o, now, api := qrFixture(t)
	api.body = ""
	*now = o.CreatedAt.Add(10 * time.Second)
	checkQR(t, s, api, true)
	*now = now.Add(time.Second)
	notifyQR(t, s, o)
	notifyQR(t, s, o)
	var received, next time.Time
	if err := s.pool.QueryRow(t.Context(), "SELECT qr_notified_at,next_check_at FROM payment_orders WHERE id=$1", o.ID).Scan(&received, &next); err != nil || !received.Equal(*now) || !next.Equal(o.CreatedAt.Add(15*time.Second)) {
		t.Fatal(received, next, err)
	}
	checkQR(t, s, api, false)
	*now = next
	checkQR(t, s, api, true)
}

func TestQRWebhookDuringLookup(t *testing.T) {
	s, _, o, now, api := qrFixture(t)
	*now = o.CreatedAt.Add(10 * time.Second)
	api.before = func() { notifyQR(t, s, o) }
	checkQR(t, s, api, true)
	api.before = nil
	// The in-flight notification wakes one immediate lookup. If it is
	// still empty, subsequent lookups wait two seconds.
	checkQR(t, s, api, true)
	checkQR(t, s, api, false)
	*now = now.Add(2 * time.Second)
	api.body = bankReceipt(o.Invoice, "2026-01-02 10:04:09")
	checkQR(t, s, api, true)
}

func TestQRWebhookAfterExpiry(t *testing.T) {
	s, _, o, now, api := qrFixture(t)
	*now = o.ExpiresAt
	checkQR(t, s, api, true)
	*now = now.Add(time.Second)
	notifyQR(t, s, o)
	notifyQR(t, s, o)
	if len(s.paymentWake) != 1 {
		t.Fatal("expected a single buffered wake-up")
	}
	checkQR(t, s, api, true)
	*now = now.Add(2 * time.Second)
	api.body = bankReceipt(o.Invoice, "2026-01-02 10:18:55")
	checkQR(t, s, api, true)
	var credited bool
	if err := s.pool.QueryRow(t.Context(), "SELECT credited_at IS NOT NULL FROM payment_orders WHERE id=$1", o.ID).Scan(&credited); err != nil || !credited {
		t.Fatal(credited, err)
	}
}
