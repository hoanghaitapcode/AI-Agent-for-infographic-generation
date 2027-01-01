package billing

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"infocraft.local/api/internal/billing/sepay"
)

type transferGateway struct {
	body   string
	before func()
}

func (g transferGateway) RoundTrip(*http.Request) (*http.Response, error) {
	if g.before != nil {
		g.before()
	}
	if g.body == "" {
		return &http.Response{StatusCode: 404, Body: http.NoBody}, nil
	}
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(g.body))}, nil
}

func TestPaymentNotificationConflictAndAuthority(t *testing.T) {
	s, owner := paymentFixture(t)
	otherMerchant := *s
	otherMerchant.cfg.MerchantID = "OTHER"
	if err := otherMerchant.BindPaymentEnvironment(t.Context()); err == nil {
		t.Fatal("wallet accepted a different merchant")
	}
	r := paymentCall(s, owner, "POST", paymentEndpoint, paymentRequest)
	var response struct {
		Order struct{ ID, InvoiceNumber string }
	}
	if err := json.Unmarshal(r.Body.Bytes(), &response); err != nil || r.Code != 201 {
		t.Fatal(r.Code, r.Body.String())
	}
	notice := paymentNotification(response.Order.InvoiceNumber, owner.String())
	post := func(amount string, expected string) {
		t.Helper()
		delivery := strings.Replace(notice, `"order":{`, `"order":{"order_amount":"`+amount+`",`, 1)
		if w := callback(s, s.cfg.IPNSecret, delivery); w.Code != 200 {
			t.Fatal(w.Code, w.Body.String())
		}
		w := paymentCall(s, owner, "GET", paymentEndpoint+"/"+response.Order.ID, "")
		if !strings.Contains(w.Body.String(), `"status":"`+expected+`"`) {
			t.Errorf("after %s, expected %s, got %s", amount, expected, w.Body.String())
		}
	}
	post("37500.00", "pending")
	post("37500", "pending")
	post("37499", "review")
	if any, _, err := s.checkNextPayment(t.Context(), transferGateway{}); err != nil || any {
		t.Fatal("quarantined order was still scheduled")
	}
}

func TestPaymentExpiryAndPendingGateway(t *testing.T) {
	for _, withNotification := range []bool{true, false} {
		t.Run(fmt.Sprint(withNotification), func(t *testing.T) {
			s, owner := paymentFixture(t)
			start := time.Now().UTC().Truncate(time.Second)
			now := start
			s.now = func() time.Time { return now }
			r := paymentCall(s, owner, "POST", paymentEndpoint, paymentRequest)
			var response struct {
				Order struct{ ID, InvoiceNumber string }
			}
			if err := json.Unmarshal(r.Body.Bytes(), &response); err != nil || r.Code != 201 {
				t.Fatal(r.Code, r.Body.String())
			}
			if withNotification {
				notice := paymentNotification(response.Order.InvoiceNumber, owner.String())
				if w := callback(s, s.cfg.IPNSecret, notice); w.Code != 200 {
					t.Fatal(w.Code)
				}
			}
			for _, offset := range []time.Duration{30 * time.Second, 15 * time.Minute, time.Hour, 24 * time.Hour} {
				now = start.Add(offset)
				if ok, _, err := s.checkNextPayment(t.Context(), transferGateway{}); err != nil || !ok {
					t.Fatalf("check %s: %v %v", offset, ok, err)
				}
				expect := "pending"
				if !withNotification && offset >= 15*time.Minute {
					expect = "expired"
				}
				if withNotification && offset >= 24*time.Hour {
					expect = "review"
				}
				w := paymentCall(s, owner, "POST", paymentEndpoint, paymentRequest)
				if !strings.Contains(w.Body.String(), `"status":"`+expect+`"`) ||
					(offset >= 15*time.Minute && !strings.Contains(w.Body.String(), `"checkout":null`)) {
					t.Fatalf("at %s: %s", offset, w.Body.String())
				}
			}
		})
	}
}

func TestPaymentRecoveryAndReversal(t *testing.T) {
	for _, tc := range []struct {
		name            string
		ipn, voidDuring bool
		delay           time.Duration
		status          string
		credits         int64
	}{
		{"without IPN", false, false, 30 * time.Second, "paid", 37500},
		{"delayed gateway", true, false, time.Hour, "paid", 37500},
		{"late capture", false, false, time.Hour, "review", 0},
		{"void before commit", true, true, 0, "review", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, owner := paymentFixture(t)
			clock := time.Now().UTC()
			s.now = func() time.Time { return clock }
			r := paymentCall(s, owner, "POST", paymentEndpoint, paymentRequest)
			var result struct {
				Order struct{ ID, InvoiceNumber string }
			}
			if err := json.Unmarshal(r.Body.Bytes(), &result); err != nil || r.Code != 201 {
				t.Fatal(r.Code, r.Body.String())
			}
			o := result.Order
			txn := owner.String()
			ipn := paymentNotification(o.InvoiceNumber, txn)
			balances := func(expected int64, locked bool) {
				t.Helper()
				var available int64
				var count int
				var flag bool
				err := s.pool.QueryRow(t.Context(), `SELECT available,spending_locked,
                    (SELECT count(*) FROM credit_entries WHERE owner_id=$1 AND kind='grant')
                    FROM credit_accounts WHERE owner_id=$1`, owner).Scan(&available, &flag, &count)
				if err != nil || available != expected || count > 1 || flag != locked {
					t.Fatalf("available %d grants %d locked %v error %v", available, count, flag, err)
				}
			}
			send := func(body string) {
				t.Helper()
				if r := callback(s, s.cfg.IPNSecret, body); r.Code != 200 {
					t.Fatal(r.Code, r.Body.String())
				}
			}
			if tc.ipn {
				send(ipn)
				send(ipn)
				balances(0, false)
			}
			clock = clock.Add(tc.delay)
			body := fmt.Sprintf(`{"data":{"order_invoice_number":%q,"order_id":"P123","order_status":"CAPTURED","order_amount":"37500.00","order_currency":"VND","transactions":[{"id":%q,"transaction_currency":"VND","transaction_amount":"37500","payment_method":"BANK_TRANSFER","transaction_type":"PAYMENT","transaction_status":"APPROVED"}]}}`, o.InvoiceNumber, txn)
			void := strings.Replace(ipn, "ORDER_PAID", "TRANSACTION_VOID", 1)
			gateway := transferGateway{body: body, before: func() {
				if other, _, err := s.checkNextPayment(t.Context(), transferGateway{}); err != nil || other {
					t.Fatalf("lease stolen: %v %v", other, err)
				}
				if tc.voidDuring {
					send(void)
				}
			}}
			if processed, _, err := s.checkNextPayment(t.Context(), gateway); err != nil || !processed {
				t.Fatalf("verify: %v %v", processed, err)
			}
			r = paymentCall(s, owner, "GET", paymentEndpoint+"/"+o.ID, "")
			if !strings.Contains(r.Body.String(), `"status":"`+tc.status+`"`) {
				t.Fatalf("result %s", r.Body.String())
			}
			balances(tc.credits, false)
			if tc.status == "paid" {
				send(ipn)
				balances(37500, false)
				send(void)
				balances(37500, true)
				r = paymentCall(s, owner, "GET", paymentEndpoint+"/"+o.ID, "")
				if !strings.Contains(r.Body.String(), `"status":"review"`) || strings.Contains(r.Body.String(), `"creditedAt":null`) {
					t.Fatalf("reversal: %s", r.Body.String())
				}
			}
		})
	}
}

func TestPaymentLostLeaseAndRestart(t *testing.T) {
	s, owner := paymentFixture(t)
	clock := time.Now().UTC()
	s.now = func() time.Time { return clock }
	r := paymentCall(s, owner, "POST", paymentEndpoint, paymentRequest)
	var response struct {
		Order struct{ ID, InvoiceNumber string }
	}
	if err := json.Unmarshal(r.Body.Bytes(), &response); err != nil || r.Code != 201 {
		t.Fatal(r.Code, r.Body.String())
	}
	o := response.Order
	clock = clock.Add(30 * time.Second)
	gateway := transferGateway{body: fmt.Sprintf(`{"data":{"order_invoice_number":%q,"order_status":"CAPTURED","order_amount":"37500","order_currency":"VND","transactions":[{"id":%q,"transaction_currency":"VND","transaction_amount":"37500","payment_method":"BANK_TRANSFER","transaction_type":"PAYMENT","transaction_status":"APPROVED"}]}}`, o.InvoiceNumber, owner.String())}
	gateway.before = func() {
		// Another worker reacquires the abandoned order and sees a temporary 404.
		clock = clock.Add(31 * time.Second)
		if ok, _, err := s.checkNextPayment(t.Context(), transferGateway{}); err != nil || !ok {
			t.Fatalf("recovery: %v %v", ok, err)
		}
	}
	if ok, _, err := s.checkNextPayment(t.Context(), gateway); err != nil || !ok {
		t.Fatalf("stale lookup: %v %v", ok, err)
	}
	r = paymentCall(s, owner, "GET", paymentEndpoint+"/"+o.ID, "")
	if !strings.Contains(r.Body.String(), `"status":"pending"`) {
		t.Fatalf("stale result accepted: %s", r.Body.String())
	}
	restarted := New(s.pool, s.cfg)
	restarted.now = s.now
	clock = clock.Add(time.Minute)
	gateway.before = nil
	if ok, _, err := restarted.checkNextPayment(t.Context(), gateway); err != nil || !ok {
		t.Fatalf("new worker: %v %v", ok, err)
	}
	r = paymentCall(restarted, owner, "GET", paymentEndpoint+"/"+o.ID, "")
	if !strings.Contains(r.Body.String(), `"status":"paid"`) {
		t.Fatalf("could not recover: %s", r.Body.String())
	}
}

func TestPaymentDecisionCreditBoundaries(t *testing.T) {
	created := time.Unix(1700000000, 0)
	expires := created.Add(time.Hour)
	deadline := created.Add(paymentVerificationWindow)
	paid := sepay.Verification{Status: sepay.VerificationPaid}
	for _, tc := range []struct {
		name, status string
		qr, credited bool
		observed     time.Time
		want         paymentAction
	}{
		{"gateway before expiry", "pending", false, false, expires.Add(-time.Nanosecond), paymentAction{status: "paid", credit: true}},
		{"gateway at expiry", "pending", false, false, expires, paymentAction{review: "late_payment"}},
		{"QR at verification deadline", "expired", true, false, deadline, paymentAction{status: "paid", credit: true}},
		{"QR after deadline", "expired", true, false, deadline.Add(time.Nanosecond), paymentAction{review: "late_payment"}},
		{"already credited", "paid", true, true, deadline, paymentAction{status: "paid"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			order := paymentState{created: created, expires: expires, status: tc.status}
			order.transaction.Valid = tc.credited
			got, err := paymentDecision(order, paid, tc.qr, nil, tc.observed, tc.observed)
			if err != nil || got != tc.want {
				t.Fatalf("got %+v, %v, want %+v", got, err, tc.want)
			}
		})
	}
}
