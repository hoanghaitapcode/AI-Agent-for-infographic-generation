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
