package sepay_test

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type fakeSePay func(*http.Request) *http.Response

func (f fakeSePay) RoundTrip(r *http.Request) (*http.Response, error) { return f(r), nil }

const paymentTxn = `{"id":"43a07445-529b-4f40-9d28-0a4185679c7b","transaction_currency":"VND","transaction_amount":"50000","payment_method":"BANK_TRANSFER","transaction_type":"PAYMENT","transaction_status":"APPROVED"}`
const paidDetail = `{"data":{"order_invoice_number":"IC0001","order_status":"CAPTURED","order_amount":"50000.00","order_currency":"VND","order_id":"PAY123","transactions":[` + paymentTxn + `]}}`

func TestVerifyTransferRequiresUniqueMatchingRESTPayment(t *testing.T) {
	c := example()
	for _, tc := range []struct {
		body    string
		verdict string
	}{
		{paidDetail, "paid"},
		{strings.Replace(paidDetail, ".00", ".01", 1), "review"},
		{strings.Replace(paidDetail, `"50000"`, `"49999"`, 1), "review"},
		{strings.Replace(paidDetail, `"50000"`, `"+50000"`, 1), "review"},
		{strings.Replace(paidDetail, "VND", "USD", 1), "review"},
		{strings.Replace(paidDetail, "IC0001", "IC0002", 1), "review"},
		{strings.Replace(paidDetail, "BANK_TRANSFER", "CARD", 1), "review"},
		{strings.Replace(paidDetail, paymentTxn, paymentTxn+","+paymentTxn, 1), "review"},
		{strings.Replace(paidDetail, paymentTxn, "", 1), "review"},
		{strings.Replace(paidDetail, "APPROVED", "VOIDED", 1), "review"},
		{strings.Replace(paidDetail, "43a07445", "!badUUID", 1), "review"},
		{strings.Replace(paidDetail, `"order_status"`, `"order_status":"CANCELLED","order_status"`, 1), "review"},
		{`{"data":{"order_invoice_number":"IC0001","order_status":"CANCELLED","transactions":[]}}`, "cancelled"},
		{`{"data":{"order_invoice_number":"IC0001","order_status":"AUTHENTICATION_NOT_NEEDED","transactions":[]}}`, "pending"},
	} {
		rt := fakeSePay(func(r *http.Request) *http.Response {
			user, pass, ok := r.BasicAuth()
			if !ok || user != c.MerchantID || pass != c.SecretKey || r.Method != "GET" || r.URL.String() != "https://pgapi-sandbox.sepay.vn/v1/order/detail/IC0001" || r.Header.Get("Cookie") != "" {
				t.Error("invalid verification request")
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(tc.body))}
		})
		result := c.Verify(context.Background(), rt, "IC0001", "IC_CUS_01", 50000)
		if result.Status != tc.verdict {
			t.Errorf("%s: got %+v, want %s", tc.body, result, tc.verdict)
		}
		if result.Status == "paid" && result.TransactionID != "43a07445-529b-4f40-9d28-0a4185679c7b" {
			t.Error("wrong transaction")
		}
	}
}

func TestProductionTransferUsesLiveHosts(t *testing.T) {
	c := example()
	c.Environment = "production"
	c.SecretKey = "spsk_test_example"
	if c.Validate() == nil {
		t.Fatal("production accepted a sandbox secret")
	}
	c.SecretKey = "example-only"
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	form := c.Checkout("099a4f55-2c50-4490-8517-be4e38b9dbf1", "IC0001", "IC_CUS_01", 50000)
	if form.Action != "https://pay.sepay.vn/v1/checkout/init" || form.Method != "POST" {
		t.Fatal("incorrect production checkout")
	}
	result := c.Verify(t.Context(), fakeSePay(func(r *http.Request) *http.Response {
		if r.URL.String() != "https://pgapi.sepay.vn/v1/order/detail/IC0001" || r.Method != "GET" {
			t.Error("incorrect production order lookup")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(paidDetail))}
	}), "IC0001", "IC_CUS_01", 50000)
	if result.Status != "paid" {
		t.Fatal("expected paid status for matching transfer")
	}
}

func TestVerifyTransferRetry(t *testing.T) {
	for _, code := range []int{302, 404, 429, 503} {
		count := 0
		result := example().Verify(t.Context(), fakeSePay(func(*http.Request) *http.Response {
			count++
			return &http.Response{StatusCode: code, Header: http.Header{"Retry-After": {"240"}, "Location": {"https://untrusted.invalid"}}, Body: http.NoBody}
		}), "IC0001", "IC_CUS_01", 50000)
		want := "retry"
		if code == http.StatusNotFound {
			want = "pending"
		}
		if count != 1 || result.Status != want || result.HTTPCode != code {
			t.Errorf("response %d: %+v", code, result)
		}
		if code == 429 && result.RetryAfter != 240*time.Second {
			t.Error("ignores Retry-After")
		}
	}
}
