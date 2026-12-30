package provider

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"time"

	"golang.org/x/sync/singleflight"
	"infocraft.local/api/internal/billing"
)

type PriceTier = billing.PriceTier
type ImagePrices = billing.Prices

func (p *GPTi2Pricing) Defaults() (string, string, string) {
	return p.defaults.Model, p.defaults.DefaultSize, p.defaults.DefaultQuality
}

type GPTi2Pricing struct {
	defaults ImagePrices
	client   http.Client
	now      func() time.Time
	group    singleflight.Group
	cached   *ImagePrices
	retryAt  time.Time
}

func NewGPTi2Pricing(model, size, quality string) *GPTi2Pricing {
	cfg := Config{Model: model, Size: size, Quality: quality}
	cfg.gpti2Defaults()
	return &GPTi2Pricing{
		defaults: ImagePrices{Model: cfg.Model, DefaultSize: cfg.Size, DefaultQuality: cfg.Quality},
		client: http.Client{
			Timeout:       3 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		now: time.Now,
	}
}

var errPricingUnavailable = errors.New("GPTi2 pricing unavailable")

// Current coalesces concurrent requests. Only the singleflight callback accesses
// cache state. A disconnected user cannot cancel the shared, time-limited fetch.
func (p *GPTi2Pricing) Current(ctx context.Context) (*ImagePrices, error) {
	result := p.group.DoChan("pricing", func() (any, error) {
		now := p.now()
		if p.cached != nil && now.Before(p.cached.ValidUntil) {
			return p.cached, nil
		}
		if now.Before(p.retryAt) {
			return nil, errPricingUnavailable
		}
		prices, err := p.fetch()
		if err != nil {
			p.retryAt = p.now().Add(10 * time.Second)
			return nil, err
		}
		prices.ValidUntil = p.now().UTC().Add(5 * time.Minute)
		p.cached = prices
		return prices, nil
	})
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case r := <-result:
		if r.Err != nil {
			return nil, r.Err
		}
		return r.Val.(*ImagePrices), nil
	}
}

type gpti2Tiers struct {
	Tiers []struct {
		Size     string `json:"size"`
		Quality  string `json:"quality"`
		PriceVND int    `json:"price_vnd"`
	} `json:"tiers"`
}

var dimensionPair = regexp.MustCompile(`^[1-9][0-9]{0,4}x[1-9][0-9]{0,4}$`)

func (p *GPTi2Pricing) fetch() (*ImagePrices, error) {
	// Always use the public catalogue. Never forward API keys, cookies or image inputs.
	resp, err := p.client.Get(gpti2PublicBase + "/pricing")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, errPricingUnavailable
	}
	const limit = 1 << 20
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil || len(data) > limit {
		return nil, errPricingUnavailable
	}
	var catalog struct {
		gpti2Tiers
		Currency            string                `json:"currency"`
		ModelPricing        map[string]gpti2Tiers `json:"model_pricing"`
		EditSurcharge       *int                  `json:"edit_surcharge_vnd"`
		PromptMax           int                   `json:"prompt_max_tokens"`
		PromptFree          *int                  `json:"prompt_free_tokens"`
		PromptFee           *int                  `json:"prompt_surcharge_per_1k_tokens"`
		PromptTokensPerChar map[string]float64    `json:"prompt_tokens_per_char"`
	}
	const maxSafeInt = 1<<53 - 1
	if json.Unmarshal(data, &catalog) != nil || catalog.Currency != "VND" ||
		catalog.EditSurcharge == nil || *catalog.EditSurcharge < 0 || int64(*catalog.EditSurcharge) > maxSafeInt ||
		catalog.PromptMax <= 0 || int64(catalog.PromptMax) > maxSafeInt ||
		catalog.PromptFree == nil || *catalog.PromptFree < 0 || *catalog.PromptFree > catalog.PromptMax ||
		catalog.PromptFee == nil || *catalog.PromptFee < 0 || int64(*catalog.PromptFee) > maxSafeInt {
		return nil, errPricingUnavailable
	}
	prices := p.defaults
	prices.EditSurchargeVND = *catalog.EditSurcharge
	prices.PromptMaxTokens = catalog.PromptMax
	prices.PromptFreeTokens = *catalog.PromptFree
	prices.PromptSurchargePer1K = *catalog.PromptFee
	prices.PromptTokensPerChar = catalog.PromptTokensPerChar
	for _, key := range []string{"ascii", "latinDau", "cjk", "hangul", "cjkDau", "khac"} {
		if prices.PromptTokensPerChar[key] <= 0 {
			return nil, errPricingUnavailable
		}
	}
	tiers := catalog.Tiers
	if specific, ok := catalog.ModelPricing[prices.Model]; ok {
		tiers = specific.Tiers
	}
	seen := make(map[[2]string]bool, len(tiers))
	for _, tier := range tiers {
		key := [2]string{tier.Size, tier.Quality}
		if seen[key] || !dimensionPair.MatchString(tier.Size) || tier.PriceVND <= 0 ||
			int64(tier.PriceVND) > maxSafeInt-int64(prices.EditSurchargeVND) ||
			(tier.Quality != "low" && tier.Quality != "medium" && tier.Quality != "high") {
			return nil, errPricingUnavailable
		}
		seen[key] = true
		prices.Tiers = append(prices.Tiers, PriceTier{Size: tier.Size, Quality: tier.Quality, PriceVND: tier.PriceVND})
	}
	if !seen[[2]string{prices.DefaultSize, prices.DefaultQuality}] {
		return nil, errPricingUnavailable
	}
	return &prices, nil
}
