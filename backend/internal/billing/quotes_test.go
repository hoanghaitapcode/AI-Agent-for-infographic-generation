package billing

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestQuoteIsBoundToInputAndOwner(t *testing.T) {
	s := fixture()
	ctx := context.Background()
	item := Item{Binding: "source-v1", Prompt: "x", Edit: true}
	q, err := s.Quote(ctx, "alice", "project", "edit", []Item{item})
	if err != nil || q.TotalCredits != 110 {
		t.Fatalf("quote = %+v, err %v", q, err)
	}
	if _, err = s.Authorize(ctx, "alice", "edit", q.QuoteToken, []Item{item}); err != nil {
		t.Fatal(err)
	}
	for _, v := range []Item{{Binding: "source-v2", Prompt: "x", Edit: true}, {Binding: "source-v1", Prompt: "y", Edit: true}} {
		if _, err = s.Authorize(ctx, "alice", "edit", q.QuoteToken, []Item{v}); err != QuoteMismatch {
			t.Fatal(err)
		}
	}
	if _, err = s.Authorize(ctx, "mallory", "edit", q.QuoteToken, []Item{item}); err != QuoteMismatch {
		t.Fatal(err)
	}
	s.now = func() time.Time { return q.ExpiresAt }
	if _, err = s.Authorize(ctx, "alice", "edit", q.QuoteToken, []Item{item}); err != QuoteExpired {
		t.Fatal(err)
	}
}
func fixture() *Service {
	now := time.Now().UTC()
	p := &Prices{Model: "gpt-image-2", DefaultSize: "1024x1024", DefaultQuality: "low", EditSurchargeVND: 60, PromptFreeTokens: 1500, PromptMaxTokens: 6000, PromptSurchargePer1K: 50, PromptTokensPerChar: map[string]float64{"ascii": 0.25, "latinDau": 0.5, "hangul": 1, "cjk": 1, "cjkDau": 1, "khac": 1}, ValidUntil: now.Add(time.Minute * 5)}
	for _, size := range strings.Fields(Sizes) {
		for _, quality := range []string{"low", "medium", "high"} {
			p.Tiers = append(p.Tiers, PriceTier{size, quality, 50})
		}
	}
	return New(nil, Config{PaymentConfig: PaymentConfig{Environment: "sandbox"}, SpendingEnabled: true, QuoteKey: []byte(strings.Repeat("a", 32)), Model: p.Model, Size: p.DefaultSize, Quality: p.DefaultQuality, Pricing: func(context.Context) (*Prices, error) { return p, nil }})
}
func TestPricingBindsPreparedPromptToModelAndRetainsApprovedPrice(t *testing.T) {
	ctx := context.Background()
	s := fixture()
	p, _ := s.cfg.Pricing(ctx)
	items := []Item{{Prompt: strings.Repeat("a", 6000)}}
	s.cfg.FormatPrompt = func(text string, styled bool) string { return text + "á" }
	q, err := s.Quote(ctx, "owner", "project", "generate", items)
	if err != nil || q.Lines[0].PromptTokensEstimated != 1501 || q.Lines[0].PromptSurchargeVND != 1 || q.TotalCredits != 51 {
		t.Fatalf("long prompt: %#v %v", q, err)
	}
	p.Tiers[0].PriceVND = 900
	a, err := s.Authorize(ctx, "owner", "generate", q.QuoteToken, items)
	if err != nil || a.TotalCredits != 51 {
		t.Fatalf("old approval changed: %+v %v", a, err)
	}
	s.cfg.Model = "other"
	if _, err = s.Authorize(ctx, "owner", "generate", q.QuoteToken, items); err != QuoteMismatch {
		t.Fatal(err)
	}
	s.cfg.Model = p.Model
	p.Tiers = p.Tiers[1:]
	if _, err = s.Quote(ctx, "owner", "project", "generate", items); err != PricingUnavailable {
		t.Fatal(err)
	}
}
