package provider

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
)

// displayPrice preserves the legacy estimate. The ledger only consumes FinalPriceVND.
func displayPrice(final, estimate *int64) int {
	if final != nil {
		return int(*final)
	}
	if estimate != nil {
		return int(*estimate)
	}
	return 0
}
func FormatGenerationPrompt(prompt string, styled bool) string {
	return formatGenerationPrompt(prompt, styled)
}

// LookupCost is read-only. An absent terminal price remains unresolved.
func (a *GPTi2Adapter) LookupCost(ctx context.Context, id string) (*int64, error) {
	if id == "" || id == "." || id == ".." || len(id) > 200 || strings.ContainsAny(id, "/\\?#") {
		return nil, errors.New("invalid provider job")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(a.cfg.BaseURL, "/")+"/images/jobs/"+url.PathEscape(id), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+a.cfg.APIKey)
	client := *a.cfg.HTTPClient
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := requestGPTi2Edit(&client, req)
	if err != nil {
		return nil, err
	}
	if resp.Error != nil || resp.Status != statusSucceeded || resp.ID != "" && resp.ID != id {
		return nil, errors.New("unconfirmed provider result")
	}
	return resp.PriceVND, nil
}
