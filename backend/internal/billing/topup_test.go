package billing

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"infocraft.local/api/internal/platform/identity"
	"infocraft.local/api/internal/testutil"
)

const paymentKey = "2d08cd30-f225-450e-9298-a44ab78b3844"
const paymentEndpoint = "/api/v1/billing/orders"
const paymentRequest = `{"idempotencyKey":"` + paymentKey + `","amountVnd":37500}`

func testTopupService() *Service {
	return &Service{cfg: Config{PaymentConfig: PaymentConfig{
		Environment: "sandbox", TopupsEnabled: true, MerchantID: "EXAMPLE_MERCHANT",
		SecretKey: "infocraft-example-only", IPNSecret: "example-notification-only",
		ReturnOrigin: "https://app.example.org", MinTopupVND: 10000, MaxTopupVND: 5000000,
	}}, now: time.Now}
}

func paymentCall(s *Service, owner pgtype.UUID, method, path, body string) *httptest.ResponseRecorder {
	router := chi.NewRouter()
	router.Route("/api/v1", s.PaymentRoutes)
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req.WithContext(identity.WithUserID(req.Context(), owner)))
	return rec
}

func TestOrderValidation(t *testing.T) {
	s := testTopupService()
	id := pgtype.UUID{Valid: true, Bytes: [16]byte{1}}
	for _, tc := range []struct{ body, code string }{
		{"{}", "invalid_request"},
		{strings.Replace(paymentRequest, "37500", "37500.1", 1), "invalid_request"},
		{strings.Replace(paymentRequest, "37500", "37500, \"credits\": 100000", 1), "invalid_request"},
		{strings.Replace(paymentRequest, "37500", "37500, \"amountVnd\": 100000", 1), "invalid_json"},
		{paymentRequest + " {}", "invalid_json"},
		{strings.Repeat(" ", 1<<20) + paymentRequest, "payload_too_large"},
		{strings.Replace(paymentRequest, paymentKey, "00000000-0000-0000-0000-000000000000", 1), "invalid_request"},
	} {
		r := paymentCall(s, id, http.MethodPost, paymentEndpoint, tc.body)
		if !strings.Contains(r.Body.String(), tc.code) {
			t.Errorf("wanted %s, got %d %s", tc.code, r.Code, r.Body.String())
		}
	}
	for _, query := range []string{"limit=0", "offset=-1", "limit=200", "owner=another", "offset=1&offset=2"} {
		if r := paymentCall(s, id, http.MethodGet, paymentEndpoint+"?"+query, ""); r.Code != 400 {
			t.Errorf("%s: got %d", query, r.Code)
		}
	}
}

func paymentFixture(t *testing.T) (*Service, pgtype.UUID) {
	t.Helper()
	s := testTopupService()
	s.pool = testutil.Database(t)
	owner := testutil.Owner(t, s.pool)
	if err := s.BindPaymentEnvironment(t.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for _, q := range []string{
			"DELETE FROM payment_events WHERE order_id IN (SELECT id FROM payment_orders WHERE owner_id=$1)",
			"DELETE FROM credit_entries WHERE owner_id=$1",
			"DELETE FROM payment_orders WHERE owner_id=$1",
			"DELETE FROM credit_accounts WHERE owner_id=$1",
		} {
			if _, err := s.pool.Exec(context.Background(), q, owner); err != nil {
				t.Error(err)
			}
		}
	})
	return s, owner
}

func TestPaymentOrderIdempotent(t *testing.T) {
	s, owner := paymentFixture(t)
	results := make(chan *httptest.ResponseRecorder, 2)
	for range 2 {
		go func() { results <- paymentCall(s, owner, "POST", paymentEndpoint, paymentRequest) }()
	}
	var id string
	codes := map[int]int{}
	for range 2 {
		r := <-results
		codes[r.Code]++
		var result struct {
			Order struct {
				ID, Status string
				Credits    int64
			}
			Checkout struct{ Action string }
		}
		if err := json.Unmarshal(r.Body.Bytes(), &result); err != nil || result.Order.ID == "" || result.Order.Status != "pending" ||
			result.Order.Credits != 37500 || result.Checkout.Action != "https://pay-sandbox.sepay.vn/v1/checkout/init" || (id != "" && id != result.Order.ID) {
			t.Fatalf("response %d %s", r.Code, r.Body.String())
		}
		id = result.Order.ID
	}
	if codes[201] != 1 || codes[200] != 1 {
		t.Fatal(codes)
	}
	for _, path := range []string{paymentEndpoint, paymentEndpoint + "/" + id} {
		if r := paymentCall(s, owner, "GET", path, ""); r.Code != 200 || !strings.Contains(r.Body.String(), id) {
			t.Fatal(r.Code, r.Body.String())
		}
	}
	if r := paymentCall(s, testutil.Owner(t, s.pool), "GET", paymentEndpoint+"/"+id, ""); r.Code != 404 {
		t.Fatal(r.Code)
	}
	s.cfg.TopupsEnabled = false
	s.cfg.MinTopupVND = 50000
	if r := paymentCall(s, owner, "POST", paymentEndpoint, paymentRequest); r.Code != 200 || !strings.Contains(r.Body.String(), `"checkout":null`) {
		t.Fatal(r.Code, r.Body.String())
	}
	if r := paymentCall(s, owner, "POST", paymentEndpoint, strings.Replace(paymentRequest, "37500", "50000", 1)); r.Code != 409 {
		t.Fatal(r.Code)
	}
	if r := paymentCall(s, owner, "POST", paymentEndpoint, fmt.Sprintf(`{"amountVnd":50000,"idempotencyKey":"%s"}`, id)); r.Code != 503 {
		t.Fatal(r.Code)
	}
}
