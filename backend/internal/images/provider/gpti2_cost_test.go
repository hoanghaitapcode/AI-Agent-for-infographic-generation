package provider

import (
	"context"
	"infocraft.local/api/internal/images"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAsyncPriceEvidence(t *testing.T) {
	for _, tc := range []struct {
		value  string
		absent bool
		amount int64
	}{{"", true, 0}, {`,"price_vnd":0`, false, 0}, {`,"price_vnd":30`, false, 30}} {
		accepted := false
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == "POST" {
				io.WriteString(w, `{"id":"real_1","status":"queued","price_vnd":80}`)
				return
			}
			io.WriteString(w, `{"status":"succeeded","id":"real_1","data":[{"b64_json":"YWJj"}]`+tc.value+"}")
		}))
		adapter := NewGPTi2Adapter(Config{BaseURL: server.URL, APIKey: "test"})
		got, err := adapter.Execute(context.Background(), images.GenerateRequest{Prompt: "abc", OnAccepted: func(id string, price *int64) error {
			accepted = id == "real_1" && price != nil && *price == 80
			return nil
		}}, "key")
		server.Close()
		if err != nil || !accepted || got.ActualProviderJobID != "real_1" || got.SubmittedPriceVND == nil || *got.SubmittedPriceVND != 80 || (got.FinalPriceVND == nil) != tc.absent || !tc.absent && *got.FinalPriceVND != tc.amount {
			t.Errorf("bad evidence: %#v %v", got, err)
		}
	}
}
func TestNonterminalOrConflictingImageNeverCharged(t *testing.T) {
	for _, status := range []string{"failed", "queued", "unknown", "succeeded"} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			detail := ""
			if status == "succeeded" {
				detail = `,"error":{"code":"invalid_request"}`
			}
			io.WriteString(w, `{"status":"`+status+`","price_vnd":50,"data":[{"b64_json":"iVBORw0KGgp0ZXN0"}]`+detail+"}")
		}))
		a := NewGPTi2Adapter(Config{BaseURL: server.URL, APIKey: "test"})
		res, err := a.Edit(context.Background(), images.GenerateRequest{Prompt: "abc"}, "edit", []byte("\x89PNG\r\n\x1a\ntest"), "image/png")
		server.Close()
		if err == nil || res.FinalPriceVND != nil {
			t.Errorf("invalid edit %q returned chargeable result", status)
		}
	}
}
