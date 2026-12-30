package provider

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type priceTransport func(*http.Request) (*http.Response, error)

func (f priceTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

const publicPricing = `{
  "currency":"VND","edit_surcharge_vnd":60,"prompt_free_tokens":1500,"prompt_max_tokens":12000,
  "prompt_surcharge_per_1k_tokens":50,
  "prompt_tokens_per_char":{"ascii":0.17,"latinDau":1,"cjk":0.92,"hangul":0.9,"cjkDau":0.75,"khac":0.9},
  "tiers":[{"size":"1024x1024","quality":"low","price_vnd":50},{"size":"1024x1024","quality":"medium","price_vnd":340}],
  "model_pricing":{"gpt-image-2.6-flare":{"tiers":[{"size":"1024x1024","quality":"medium","price_vnd":300}]}}
}`

func TestGPTi2Estimate(t *testing.T) {
	for _, tc := range []struct {
		model, quality string
		base, edit     int
	}{
		{"", "", 50, 110},
		{"gpt-image-2.5-flare", "medium", 340, 400},
		{"gpt-image-2.6-flare", "medium", 300, 360},
	} {
		p := NewGPTi2Pricing(tc.model, "", tc.quality)
		p.client.Transport = priceTransport(func(req *http.Request) (*http.Response, error) {
			if req.Method != "GET" || req.URL.String() != "https://gpti2.store/v1/pricing" ||
				req.Header.Get("Authorization") != "" || req.Header.Get("Cookie") != "" || req.Body != nil {
				t.Error("expected anonymous public pricing lookup")
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(publicPricing))}, nil
		})
		got, err := p.Current(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		data, err := json.Marshal(got)
		if err != nil || !strings.Contains(string(data), `"editSurchargeVnd":60`) ||
			!strings.Contains(string(data), `"priceVnd":`) || !strings.Contains(string(data), `"promptSurchargePer1kTokens":50`) {
			t.Fatalf("unexpected frontend contract %s %v", data, err)
		}
		var base int
		for _, tier := range got.Tiers {
			if tier.Size == got.DefaultSize && tier.Quality == got.DefaultQuality {
				base = tier.PriceVND
			}
		}
		if base != tc.base || base+got.EditSurchargeVND != tc.edit {
			t.Errorf("unexpected prices %+v", got)
		}
	}
}

func TestGPTi2PriceRefresh(t *testing.T) {
	p := NewGPTi2Pricing("", "", "")
	now := time.Now().UTC()
	p.now = func() time.Time { return now }
	var calls atomic.Int32
	p.client.Transport = priceTransport(func(*http.Request) (*http.Response, error) {
		status, data := 200, publicPricing
		attempt := calls.Add(1)
		if attempt == 2 {
			status = 503
		} else if attempt > 2 {
			data = strings.Replace(publicPricing, `"edit_surcharge_vnd":60`, `"edit_surcharge_vnd":70`, 1)
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(data))}, nil
	})
	var readers sync.WaitGroup
	for range 20 {
		readers.Go(func() {
			got, err := p.Current(t.Context())
			if err != nil || got.EditSurchargeVND != 60 || !got.ValidUntil.Equal(now.Add(5*time.Minute)) {
				t.Errorf("initial lookup = %+v %v", got, err)
			}
		})
	}
	readers.Wait()
	if calls.Load() != 1 {
		t.Fatalf("expected a single fetch, got %d", calls.Load())
	}
	now = now.Add(5 * time.Minute)
	for range 2 {
		if prices, err := p.Current(t.Context()); err == nil || prices != nil {
			t.Fatal("expired prices reused")
		}
	}
	now = now.Add(10 * time.Second)
	got, err := p.Current(t.Context())
	if err != nil || got.EditSurchargeVND != 70 || calls.Load() != 3 {
		t.Fatalf("refresh = %+v %v, calls %d", got, err, calls.Load())
	}
}

func TestGPTi2PriceValidation(t *testing.T) {
	for _, data := range []string{
		publicPricing + "{}",
		strings.Replace(publicPricing, "VND", "USD", 1),
		strings.Replace(publicPricing, "60,", "null,", 1),
		strings.Replace(publicPricing, "340", "-1", 1),
		strings.Replace(publicPricing, "340", "9007199254740991", 1),
		strings.Replace(publicPricing, "12000", "1200", 1),
		strings.Replace(publicPricing, "medium", "low", 1),
		strings.Replace(publicPricing, "1024x1024", "512x512", 1),
	} {
		p := NewGPTi2Pricing("", "", "")
		p.client.Transport = priceTransport(func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(data))}, nil
		})
		if _, err := p.Current(context.Background()); err == nil {
			t.Errorf("accepted invalid pricing %s", data)
		}
	}
}
