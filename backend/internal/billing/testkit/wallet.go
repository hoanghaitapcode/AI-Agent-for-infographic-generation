// Package testkit supplies an isolated fake price catalogue and ledger fixtures for integration tests.
package testkit

import (
	"context"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"infocraft.local/api/internal/billing"
	"strings"
	"testing"
	"time"
)

func Service(pool *pgxpool.Pool) *billing.Service {
	p := &billing.Prices{Model: "gpt-image-2", DefaultSize: "1024x1024", DefaultQuality: "low", EditSurchargeVND: 60, PromptFreeTokens: 1500, PromptMaxTokens: 50000, PromptSurchargePer1K: 50, PromptTokensPerChar: map[string]float64{"ascii": 0.25, "latinDau": 0.5, "hangul": 1, "cjk": 1, "cjkDau": 1, "khac": 1}, ValidUntil: time.Now().UTC().Add(5 * time.Minute)}
	for _, size := range strings.Fields(billing.Sizes) {
		for _, q := range []string{"low", "medium", "high"} {
			amount := 50
			if q == "medium" {
				amount = 340
			}
			p.Tiers = append(p.Tiers, billing.PriceTier{Size: size, Quality: q, PriceVND: amount})
		}
	}
	return billing.New(pool, billing.Config{PaymentConfig: billing.PaymentConfig{Environment: "sandbox"}, SpendingEnabled: true, QuoteKey: []byte(strings.Repeat("x", 32)), Model: p.Model, Size: p.DefaultSize, Quality: p.DefaultQuality, Pricing: func(context.Context) (*billing.Prices, error) { return p, nil }})
}
func Fund(t testing.TB, pool *pgxpool.Pool, owner pgtype.UUID, amount int64) {
	t.Helper()
	ctx := context.Background()
	t.Cleanup(func() {
		for _, table := range []string{"image_usage", "credit_authorizations", "credit_entries", "credit_accounts"} {
			if _, err := pool.Exec(ctx, "DELETE FROM "+table+" WHERE owner_id=$1", owner); err != nil {
				t.Error(err)
			}
		}
	})
	if _, err := pool.Exec(ctx, `INSERT INTO credit_accounts(owner_id,available) VALUES ($1,$2) ON CONFLICT(owner_id) DO UPDATE SET available=credit_accounts.available+$2`, owner, amount); err != nil {
		t.Fatal(err)
	}
	if amount > 0 {
		if _, err := pool.Exec(ctx, `INSERT INTO credit_entries(owner_id,kind,delta_available,delta_held,order_id) VALUES ($1,'grant',$2,0,gen_random_uuid())`, owner, amount); err != nil {
			t.Fatal(err)
		}
	}
}
