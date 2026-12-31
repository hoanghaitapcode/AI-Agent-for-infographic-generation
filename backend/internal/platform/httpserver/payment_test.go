package httpserver

import (
	"context"
	"infocraft.local/api/internal/billing/testkit"
	"infocraft.local/api/internal/platform/config"
	"infocraft.local/api/internal/platform/identity"
	"infocraft.local/api/internal/testutil"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWalletRoutes(t *testing.T) {
	db := testutil.Database(t)
	id := testutil.Owner(t, db)
	cfg := config.DefaultRuntimeConfig()
	auth := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(identity.WithUserID(r.Context(), id)))
		})
	}
	for _, enabled := range []bool{false, true} {
		a := Adapters{}
		if enabled {
			a.Billing = testkit.Service(db)
		}
		router := NewRouter(db, auth, cfg, a)
		for _, path := range []string{"/api/v1/billing/account", "/api/v1/billing/entries", "/api/v1/billing/orders", "/api/v1/capabilities", "/api/payments/sepay/ipn", "/api/payments/sepay/webhook"} {
			rec := httptest.NewRecorder()
			method := "GET"
			if strings.HasPrefix(path, "/api/payments/") {
				method = "POST"
			}
			router.ServeHTTP(rec, httptest.NewRequest(method, path, nil))
			want := 200
			if path == "/api/v1/capabilities" {
				if strings.Contains(rec.Body.String(), `"billing"`) != enabled {
					t.Error(rec.Body.String())
				}
			} else if !enabled {
				want = 404
			} else if method == "POST" {
				want = 401
			}
			if rec.Code != want {
				t.Errorf("%s enabled %v got %d %s", path, enabled, rec.Code, rec.Body)
			}
		}
	}
}
func TestBillingConfiguration(t *testing.T) {
	env := map[string]string{"BILLING_ENABLED": "true", "BILLING_SPENDING_ENABLED": "true"}
	c := config.DefaultRuntimeConfig()
	get := func(k string) string { return env[k] }
	if _, _, err := ConfigureBilling(context.Background(), nil, c, get); err == nil {
		t.Fatal("enabled with no database")
	}
	env["BILLING_ENABLED"] = "false"
	if _, _, err := ConfigureBilling(context.Background(), nil, c, get); err == nil {
		t.Fatal("silent bypass with spending enabled")
	}
	delete(env, "BILLING_SPENDING_ENABLED")
	if wallet, _, err := ConfigureBilling(context.Background(), nil, c, get); err != nil || wallet != nil {
		t.Fatal("default must remain off")
	}
}
