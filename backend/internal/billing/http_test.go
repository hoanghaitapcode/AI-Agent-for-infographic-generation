package billing_test

import (
	"context"
	"github.com/go-chi/chi/v5"
	"infocraft.local/api/internal/billing"
	"infocraft.local/api/internal/billing/testkit"
	"infocraft.local/api/internal/platform/identity"
	"infocraft.local/api/internal/testutil"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWalletAndQuoteEndpoints(t *testing.T) {
	db := testutil.Database(t)
	owner := testutil.Owner(t, db)
	s := testkit.Service(db)
	r := chi.NewRouter()
	r.Route("/api/v1", func(r chi.Router) {
		s.Routes(r, func(ctx context.Context, q billing.Request) ([]billing.Item, error) {
			return []billing.Item{{Prompt: "hi"}}, nil
		}, nil)
	})
	call := func(method, path, body string, code int, want string) {
		t.Helper()
		req := httptest.NewRequest(method, "/api/v1/billing/"+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req.WithContext(identity.WithUserID(req.Context(), owner)))
		if rec.Code != code || !strings.Contains(rec.Body.String(), want) {
			t.Fatalf("got %d %s expected %s", rec.Code, rec.Body, want)
		}
	}
	call("GET", "account", "", 200, `"available":0`)
	call("GET", "entries", "", 200, `"items":[]`)
	project := `{"projectId":"` + owner.String() + `","operation":"generate"`
	call("POST", "quotes", project+`,"imageBilling":{"source":"user"}}`, 400, "invalid_request")
	call("POST", "quotes", project+`,"operation":"generate"}`, 400, "invalid_json")
	call("POST", "quotes", project+`,"model":"fake"}`, 400, "invalid_request")
	call("POST", "quotes", project+"}", 200, `"totalCredits":50`)
	testkit.Fund(t, db, owner, 10000)
	call("GET", "entries?limit=1", "", 200, `"deltaAvailable":10000`)
	if _, err := db.Exec(context.Background(), "UPDATE credit_accounts SET spending_locked=true WHERE owner_id=$1", owner); err != nil {
		t.Fatal(err)
	}
	call("GET", "account", "", 200, `"spendingEnabled":false`)
	call("POST", "quotes", project+"}", 503, "billing_unavailable")
}
