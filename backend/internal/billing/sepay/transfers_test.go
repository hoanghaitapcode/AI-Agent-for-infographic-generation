package sepay_test

import (
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"infocraft.local/api/internal/billing/sepay"
)

func TestBankTransferLookupRetry(t *testing.T) {
	order := sepay.Transfer{Code: "IC12345678ABCDEF01"}
	for _, code := range []int{http.StatusNotFound, http.StatusTooManyRequests, http.StatusServiceUnavailable} {
		transport := fakeSePay(func(*http.Request) *http.Response {
			return &http.Response{StatusCode: code, Body: http.NoBody}
		})
		result := order.Verify(t.Context(), transport, "test-token")
		if result.Status != "retry" || result.HTTPCode != code {
			t.Errorf("response %d: %+v", code, result)
		}
	}
}

func TestMBTransferWithMissingCode(t *testing.T) {
	start := time.Date(2026, 1, 2, 3, 4, 12, 700000000, time.UTC)
	order := sepay.Transfer{Bank: "MBBank", Account: "00123456", Code: "IC12345678ABCDEF01", Amount: 10000, Created: start, Expires: start.Add(15 * time.Minute)}
	const row = `{"id":"f9407819-bb07-4dcb-a544-4e38f52a89ef","transaction_date":"2026-01-02 10:04:00","account_number":"00123456","transfer_type":"in","amount_in":10000,"amount_out":0,"code":null,"transaction_content":"MB. IC12345678ABCDEF01 - CK","bank_brand_name":"MBBank"}`
	for _, test := range []struct{ name, from, to, want string }{
		{"minute precision with missing code", "", "", "paid"},
		{"empty code and lowercase", "null,\"transaction_content\":\"MB. IC12345678ABCDEF01", `"","transaction_content":"MB. ic12345678abcdef01`, "paid"},
		{"identifier suffix", order.Code, order.Code + "7", "pending"},
		{"identifier prefix", order.Code, "X" + order.Code, "pending"},
		{"two invoices", order.Code, order.Code + " IC12345678ABCDEF02", "pending"},
		{"conflicting provider code", "null", `"IC12345678ABCDEF02"`, "pending"},
		{"wrong bank", "MBBank", "ACB", "pending"},
		{"wrong account", "00123456", "00123457", "pending"},
		{"wrong amount", "10000", "11000", "review"},
		{"before start minute", "10:04:00", "10:03:00", "review"},
		{"earlier exact second", "10:04:00", "10:04:11", "review"},
		{"after expiry", "10:04:00", "10:19:13", "review"},
		{"duplicate transfer", row, row + "," + row, "review"},
	} {
		t.Run(test.name, func(t *testing.T) {
			body := `{"status":"success","data":[` + strings.Replace(row, test.from, test.to, 1) + `]}`
			transport := fakeSePay(func(*http.Request) *http.Response {
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}
			})
			if v := order.Verify(t.Context(), transport, "test-token"); v.Status != test.want {
				t.Errorf("expected %s, got %s", test.want, v.Status)
			}
		})
	}
}
