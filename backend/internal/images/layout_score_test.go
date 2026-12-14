package images

import (
	"encoding/json"
	"flag"
	"os"
	"sort"
	"testing"

	"infocraft.local/api/internal/layouts"
)

type evalScore struct {
	KindLocalized, KindMatchesReference                       int
	KindIsLayoutID                                            int
	Reviewed, TopicCorrect, StructureCorrect, SummaryFaithful int
	Attempts, Valid, Fallback                                 int
	PreferredTop1, AcceptedTop1, AcceptedTop3                 int
	VariantCases, PreferredLayoutWithVariant, CorrectPair     int
	RepeatedCases, StablePairs                                int
	MedianMS, P95MS                                           int64
}

func scoreTrials(rows []trial) evalScore {
	s := evalScore{Attempts: len(rows)}
	groups := map[string][]string{}
	var times []int64
	for _, row := range rows {
		c := row.Case
		times = append(times, row.LatencyMS)
		if c.Variant != "" {
			s.VariantCases++
		}
		if row.Actual == nil {
			s.Fallback++
			groups[c.ID] = append(groups[c.ID], "")
			continue
		}
		s.Valid++
		if expected, known := localizedKind(c.Kind, c.Locale); known && row.Actual.Kind == expected {
			s.KindMatchesReference++
		}
		for _, kind := range contentKinds {
			if (c.Locale == "vi" && row.Actual.Kind == kind.vi) || (c.Locale == "en" && row.Actual.Kind == kind.en) {
				s.KindLocalized++
				break
			}
		}
		for _, o := range layouts.Options() {
			if row.Actual.Kind == o.ID {
				s.KindIsLayoutID++
				break
			}
		}
		if r := row.Review; r != nil {
			s.Reviewed++
			if r.TopicCorrect {
				s.TopicCorrect++
			}
			if r.StructureCorrect {
				s.StructureCorrect++
			}
			if r.SummaryFaithful {
				s.SummaryFaithful++
			}
		}
		recs := row.Actual.Recommendations
		first := recs[0]
		groups[c.ID] = append(groups[c.ID], first.LayoutID+"/"+first.VariantID)
		if first.LayoutID == c.Layout {
			s.PreferredTop1++
			if c.Variant != "" {
				s.PreferredLayoutWithVariant++
				if first.VariantID == c.Variant {
					s.CorrectPair++
				}
			}
		}
		for rank, r := range recs {
			if rank >= 3 {
				break
			}
			if r.LayoutID == c.Layout || r.LayoutID == c.Alternative {
				s.AcceptedTop3++
				if rank == 0 {
					s.AcceptedTop1++
				}
				break
			}
		}
	}
	for _, pairs := range groups {
		if len(pairs) < 2 {
			continue
		}
		s.RepeatedCases++
		stable := pairs[0] != ""
		for _, pair := range pairs[1:] {
			stable = stable && pair == pairs[0]
		}
		if stable {
			s.StablePairs++
		}
	}
	if len(times) > 0 {
		sort.Slice(times, func(i, j int) bool { return times[i] < times[j] })
		s.MedianMS = (times[(len(times)-1)/2] + times[len(times)/2]) / 2
		s.P95MS = times[(len(times)*95-1)/100]
	}
	return s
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

func TestLayoutScores(t *testing.T) {
	c := evalCase{ID: "one", Layout: "linear-progression", Variant: "process", Alternative: "winding-roadmap"}
	var review layoutReview
	if err := json.Unmarshal([]byte(`{"recommendations":[{"layoutId":"linear-progression","variantId":"process"}]}`), &review); err != nil {
		t.Fatal(err)
	}
	a := trial{Case: c, Actual: &review, LatencyMS: 100}
	b := trial{Case: c, LatencyMS: 400}
	var other layoutReview
	if err := json.Unmarshal([]byte(`{"recommendations":[{"layoutId":"hub-spoke"},{"layoutId":"winding-roadmap"}]}`), &other); err != nil {
		t.Fatal(err)
	}
	d := trial{Case: c, Actual: &other, LatencyMS: 200}
	d.Case.ID = "two"
	got := scoreTrials([]trial{a, a, b, d})
	if got != (evalScore{Attempts: 4, Valid: 3, Fallback: 1, PreferredTop1: 2, AcceptedTop1: 2, AcceptedTop3: 3, VariantCases: 4, PreferredLayoutWithVariant: 2, CorrectPair: 2, RepeatedCases: 1, MedianMS: 150, P95MS: 400}) {
		t.Fatalf("%+v", got)
	}
	if scoreTrials([]trial{a, a}).StablePairs != 1 {
		t.Fatal("expected stable pair")
	}
	a.Review = &semanticReview{TopicCorrect: true, SummaryFaithful: true}
	review.Kind = "linear-progression"
	if result := scoreTrials([]trial{a, b}); result.Reviewed != 1 || result.TopicCorrect != 1 || result.StructureCorrect != 0 || result.SummaryFaithful != 1 || result.KindIsLayoutID != 1 {
		t.Fatal(result)
	}
	review.Recommendations[0].VariantID = "timeline"
	if scoreTrials([]trial{a}).CorrectPair != 0 {
		t.Fatal("wrong variant accepted")
	}
}

func TestScoreLocalizedKinds(t *testing.T) {
	c := evalCase{Kind: "sequence", Locale: "vi", Layout: "linear-progression"}
	var trials []trial
	for _, kind := range []string{"Quy trình gồm các bước tuần tự", "Các sự kiện theo thời gian", "Step-by-step process", "linear-progression", "Tổng quan nội dung"} {
		var review layoutReview
		if err := json.Unmarshal([]byte(`{"recommendations":[{"layoutId":"linear-progression","variantId":"process"}]}`), &review); err != nil {
			t.Fatal(err)
		}
		review.Kind = kind
		trials = append(trials, trial{Case: c, Actual: &review})
	}
	score := scoreTrials(trials)
	if score.KindMatchesReference != 1 || score.KindLocalized != 2 || score.KindIsLayoutID != 1 {
		t.Fatal(score)
	}
}
