//go:build layout_eval

package images

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/joho/godotenv"
)

var liveLayout = flag.String("live-layout", "", "Comma-separated case IDs or all (uses Gemini quota)")
var layoutRuns = flag.Int("layout-runs", 1, "Attempts per case")
var layoutReport = flag.String("layout-report", "", "New report file path")

type captureStatus struct {
	http.RoundTripper
	status int
}

func (c *captureStatus) RoundTrip(req *http.Request) (*http.Response, error) {
	res, err := c.RoundTripper.RoundTrip(req)
	if res != nil {
		c.status = res.StatusCode
	}
	return res, err
}

func TestLiveLayout(t *testing.T) {
	if *liveLayout == "" {
		t.Skip("opt in with -live-layout")
	}
	if *layoutRuns < 1 || *layoutRuns > 10 || *layoutReport == "" {
		t.Fatal("provide -layout-report and 1..10 runs")
	}
	cases := layoutCases(t)
	if *liveLayout != "all" {
		index := map[string]evalCase{}
		for _, c := range cases {
			index[c.ID] = c
		}
		cases = nil
		for _, id := range strings.Split(*liveLayout, ",") {
			c, ok := index[id]
			if !ok {
				t.Fatalf("unknown or duplicate ID %q", id)
			}
			cases = append(cases, c)
			delete(index, id)
		}
	}
	_ = godotenv.Load("../../.env")
	cfg := GeminiConfig{APIKey: strings.TrimSpace(os.Getenv("GEMINI_API_KEY")), Model: strings.TrimSpace(os.Getenv("GEMINI_MODEL"))}
	if cfg.APIKey == "" {
		t.Fatal("missing GEMINI_API_KEY")
	}
	g := NewGeminiEnhancer(cfg)
	transport := &captureStatus{RoundTripper: g.cfg.HTTPClient.Transport}
	g.cfg.HTTPClient.Transport = transport
	f, err := os.OpenFile(*layoutReport, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	report := struct {
		Model   string
		Started time.Time
		Planned int
		Trials  []trial
		Score   evalScore
	}{g.cfg.Model, time.Now().UTC(), len(cases) * *layoutRuns, nil, evalScore{}}
	defer func() {
		report.Score = scoreTrials(report.Trials)
		t.Logf("%+v", report.Score)
		enc := json.NewEncoder(f)
		enc.SetIndent("", "  ")
		if err := enc.Encode(report); err != nil {
			t.Error(err)
		}
	}()
	failures := 0
	for run := 1; run <= *layoutRuns; run++ {
		for _, c := range cases {
			transport.status = 0
			start := time.Now()
			ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
			review, ok := g.reviewLayout(ctx, c.Prompt, c.Locale)
			elapsed := time.Since(start).Milliseconds()
			timeout := ctx.Err() != nil
			cancel()
			row := trial{Case: c, Run: run, LatencyMS: elapsed, Status: "ok"}
			if ok {
				row.Actual = &review
				failures = 0
			} else {
				failures++
				switch {
				case timeout:
					row.Status = "timeout"
				case transport.status == 0:
					row.Status = "network"
				case transport.status == 200:
					row.Status = "invalid_response"
				default:
					row.Status = fmt.Sprintf("http_%d", transport.status)
				}
			}
			report.Trials = append(report.Trials, row)
			t.Log(c.ID, run, row.Status, elapsed)
			if failures >= 3 || transport.status == 429 || transport.status == 401 || transport.status == 403 || transport.status == 400 || transport.status == 404 {
				t.Fatalf("stopped early: %s", row.Status)
			}
		}
	}
}

var replayLayout = flag.String("replay-layout", "", "Score a saved report without calling Gemini")

func TestReplayLayout(t *testing.T) {
	if *replayLayout == "" {
		t.Skip("provide -replay-layout")
	}
	data, err := os.ReadFile(*replayLayout)
	if err != nil {
		t.Fatal(err)
	}
	var report struct{ Trials []trial }
	if err = json.Unmarshal(data, &report); err != nil || len(report.Trials) == 0 {
		t.Fatal("empty or malformed report", err)
	}
	for _, row := range report.Trials {
		if row.Case.ID == "" || row.Case.Layout == "" || row.Actual != nil && !row.Actual.valid() {
			t.Fatal("invalid trial", row.Case.ID)
		}
	}
	for _, row := range report.Trials {
		if row.Actual == nil {
			t.Log(row.Case.ID, row.Status)
			continue
		}
		if expected, ok := localizedKind(row.Case.Kind, row.Case.Locale); !ok || expected != row.Actual.Kind {
			t.Logf("%s run %d: expected kind %q, got %q", row.Case.ID, row.Run, expected, row.Actual.Kind)
		}
		top := row.Actual.Recommendations[0]
		if top.LayoutID != row.Case.Layout || top.VariantID != row.Case.Variant {
			t.Logf("%s run %d: expected %s/%s, got %s/%s", row.Case.ID, row.Run, row.Case.Layout, row.Case.Variant, top.LayoutID, top.VariantID)
		}
	}
	t.Logf("%+v", scoreTrials(report.Trials))
}
