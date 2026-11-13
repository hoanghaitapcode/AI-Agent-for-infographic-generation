package planning

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

// The dev corpus is the labelled dataset of S4-08: articles with the units,
// facts and quotes a reviewer expects, hand-written outlines and deterministic
// invalid model outputs. Tests derive everything else from these labels.
type devCorpus struct {
	Articles []devArticle `json:"articles"`
	Faults   []devFault   `json:"faults"`
}

type devArticle struct {
	ID       string       `json:"id"`
	Title    string       `json:"title"`
	Text     string       `json:"text"`
	Brief    briefContent `json:"brief"`
	Expected struct {
		Topic              string      `json:"topic"`
		MainMessage        string      `json:"mainMessage"`
		Units              []devUnit   `json:"units"`
		Ambiguities        []Ambiguity `json:"ambiguities"`
		UnmetMustKeepNotes []int       `json:"unmetMustKeepNotes"`
		Directions         struct {
			Options     []string `json:"options"`
			Unavailable []string `json:"unavailable"`
			Style       string   `json:"style"`
		} `json:"directions"`
	} `json:"expected"`
	Outlines []devOutline `json:"outlines"`
}

type devUnit struct {
	ID       string `json:"id"`
	Kind     string `json:"kind"`
	Priority string `json:"priority"`
	Text     string `json:"text"`
	Quote    string `json:"quote"`
	Facts    []struct {
		ID      string `json:"id"`
		Literal string `json:"literal"`
	} `json:"facts"`
}

type devOutline struct {
	ID             string        `json:"id"`
	DirectionID    string        `json:"directionId"`
	Style          string        `json:"style"`
	Palette        string        `json:"palette"`
	Pages          []OutlinePage `json:"pages"`
	OmittedUnitIDs []string      `json:"omittedUnitIds"`
}

type devFault struct {
	ID      string `json:"id"`
	Article string `json:"article"`
	Unit    string `json:"unit"`
	Shift   int    `json:"shift"`
	Find    string `json:"find"`
	Replace string `json:"replace"`
}

const devSourceID = "33333333-3333-4333-8333-333333333333"

func loadDevCorpus(t *testing.T) devCorpus {
	t.Helper()
	data, err := os.ReadFile("../../../contracts/fixtures/s4-dev-corpus/corpus.json")
	if err != nil {
		t.Fatal(err)
	}
	var corpus devCorpus
	if err := json.Unmarshal(data, &corpus); err != nil {
		t.Fatal(err)
	}
	if len(corpus.Articles) == 0 {
		t.Fatal("the dev corpus has no articles")
	}
	return corpus
}

func (c devCorpus) article(t *testing.T, id string) devArticle {
	t.Helper()
	for _, article := range c.Articles {
		if article.ID == id {
			return article
		}
	}
	t.Fatalf("the dev corpus has no article %q", id)
	return devArticle{}
}

func (a devArticle) input(sourceID string) AnalysisInput {
	brief, _ := json.Marshal(a.Brief)
	return AnalysisInput{SourceID: sourceID, SourceText: a.Text, SourceTitle: a.Title, Brief: brief, MustKeepNotes: a.Brief.MustKeepNotes}
}

// analysis builds the labelled analysis for a saved source. Offsets are code
// points of the one place where each labelled quote occurs.
func (a devArticle) analysis(t *testing.T, sourceID string) AnalysisContent {
	t.Helper()
	content := AnalysisContent{
		Topic: a.Expected.Topic, MainMessage: a.Expected.MainMessage, Units: []Unit{},
		Ambiguities: a.Expected.Ambiguities, UnmetMustKeepNotes: a.Expected.UnmetMustKeepNotes,
	}
	for _, label := range a.Expected.Units {
		at := strings.Index(a.Text, label.Quote)
		if at < 0 || at != strings.LastIndex(a.Text, label.Quote) {
			t.Fatalf("%s/%s: the quote must occur exactly once in the article", a.ID, label.ID)
		}
		start := utf8.RuneCountInString(a.Text[:at])
		evidence := Evidence{SourceID: sourceID, Start: start, End: start + utf8.RuneCountInString(label.Quote), Quote: label.Quote}
		unit := Unit{ID: label.ID, Text: label.Text, Kind: label.Kind, Priority: label.Priority, Evidence: []Evidence{evidence}, Facts: []Fact{}}
		for _, fact := range label.Facts {
			unit.Facts = append(unit.Facts, Fact{ID: fact.ID, Literal: fact.Literal, Evidence: evidence})
		}
		content.Units = append(content.Units, unit)
	}
	return content
}

func (a devArticle) output(t *testing.T, sourceID string) []byte {
	t.Helper()
	data, err := json.Marshal(a.analysis(t, sourceID))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// approved turns a labelled outline into the snapshot shape S4-07 reads.
func (o devOutline) approved() ApprovedOutline {
	return ApprovedOutline{DirectionID: o.DirectionID, Style: o.Style, Palette: o.Palette, Pages: o.Pages}
}

func (f devFault) apply(t *testing.T, article devArticle) []byte {
	t.Helper()
	if f.Unit != "" {
		content := article.analysis(t, devSourceID)
		for i := range content.Units {
			if content.Units[i].ID == f.Unit {
				content.Units[i].Evidence[0].Start += f.Shift
				content.Units[i].Evidence[0].End += f.Shift
				data, _ := json.Marshal(content)
				return data
			}
		}
		t.Fatalf("fault %s names a missing unit", f.ID)
	}
	valid := article.output(t, devSourceID)
	if bytes.Count(valid, []byte(f.Find)) != 1 {
		t.Fatalf("fault %s must replace exactly one place in the labelled output", f.ID)
	}
	return bytes.Replace(valid, []byte(f.Find), []byte(f.Replace), 1)
}

// S4-08 dataset: every label is grounded in its article and accepted by the
// same validators the product uses.
func TestDevCorpusLabelsAreGrounded(t *testing.T) {
	corpus := loadDevCorpus(t)
	for _, article := range corpus.Articles {
		t.Run(article.ID, func(t *testing.T) {
			if err := validateSource(sourceInput{Title: article.Title, Text: article.Text}); err != nil {
				t.Fatalf("source is not accepted: %v", err)
			}
			raw, _ := json.Marshal(article.Brief)
			if _, err := decodeBriefContent(raw); err != nil {
				t.Fatalf("brief is not accepted: %v", err)
			}
			content, issues := validateAnalysisOutput(article.input(devSourceID), article.output(t, devSourceID))
			if len(issues) != 0 {
				t.Fatalf("labelled analysis is rejected: %v", issues)
			}
			required := 0
			for _, unit := range content.Units {
				if unit.Priority == "required" {
					required++
				}
			}
			if required == 0 {
				t.Fatal("an article needs at least one required unit")
			}
			// A note is unmet exactly when the article does not contain it.
			for index, note := range article.Brief.MustKeepNotes {
				if strings.Contains(article.Text, note) == slices.Contains(article.Expected.UnmetMustKeepNotes, index) {
					t.Errorf("note %d (%q) is labelled inconsistently", index, note)
				}
			}
		})
	}
}

// S4-08 dataset: each fault fixture is rejected, a repeated fault ends the job
// after one repair, and a corrected second answer is accepted unchanged.
func TestDevCorpusFaultsAreRejected(t *testing.T) {
	corpus := loadDevCorpus(t)
	if len(corpus.Faults) == 0 {
		t.Fatal("the dev corpus has no fault fixtures")
	}
	for _, fault := range corpus.Faults {
		t.Run(fault.ID, func(t *testing.T) {
			article := corpus.article(t, fault.Article)
			input, broken := article.input(devSourceID), fault.apply(t, article)
			if _, issues := validateAnalysisOutput(input, broken); len(issues) == 0 {
				t.Fatal("the fault is accepted by the validator")
			}
			calls := 0
			always := scriptedAnalysisProvider{complete: func(context.Context, AnalysisRequest) (AnalysisResponse, error) {
				calls++
				return AnalysisResponse{Raw: broken, Model: "scripted-fault"}, nil
			}}
			_, metadata, err := Analyze(t.Context(), always, input, nil)
			var failure *AnalysisError
			if !errors.As(err, &failure) || failure.Code != "invalid_model_output" || calls != 2 || metadata.Calls != 2 {
				t.Fatalf("a repeated fault must fail after exactly one repair: calls=%d err=%v", calls, err)
			}
			calls = 0
			repaired := scriptedAnalysisProvider{complete: func(_ context.Context, request AnalysisRequest) (AnalysisResponse, error) {
				if calls++; calls == 1 {
					return AnalysisResponse{Raw: broken, Model: "scripted-fault"}, nil
				}
				if len(request.RepairIssues) == 0 {
					t.Error("the repair call carries no issues")
				}
				return AnalysisResponse{Raw: article.output(t, devSourceID), Model: "scripted-fault"}, nil
			}}
			content, _, err := Analyze(t.Context(), repaired, input, nil)
			want, _ := json.Marshal(article.analysis(t, devSourceID))
			got, _ := json.Marshal(content)
			if err != nil || calls != 2 || !bytes.Equal(got, want) {
				t.Fatalf("a corrected answer must be accepted as labelled: calls=%d err=%v", calls, err)
			}
		})
	}
}

func TestDevCorpusDirectionsMatchLabels(t *testing.T) {
	for _, article := range loadDevCorpus(t).Articles {
		t.Run(article.ID, func(t *testing.T) {
			content := article.analysis(t, devSourceID)
			result := SuggestDirections(Analysis{AnalysisContent: content}, article.Brief.Goal)
			unavailable := []string{}
			for _, item := range result.Unavailable {
				unavailable = append(unavailable, item.Format)
			}
			want := article.Expected.Directions
			if !slices.Equal(directionOptionFormats(result), want.Options) || !slices.Equal(unavailable, want.Unavailable) {
				t.Fatalf("got options %v and unavailable %v, labels say %v and %v", directionOptionFormats(result), unavailable, want.Options, want.Unavailable)
			}
			for _, option := range result.Options {
				if option.Style != want.Style || len(option.SupportingUnitIDs) == 0 {
					t.Errorf("option %s has style %q and %d supporting units", option.ID, option.Style, len(option.SupportingUnitIDs))
				}
			}
		})
	}
}

// S4-08-T03 (structural part): labelled outlines of 1, 2 and 5 pages keep every
// required unit and fact literal, declare what they omit, and fit the page and
// prompt budgets. Whether the copy keeps the meaning is a human review.
func TestDevCorpusOutlinesCoverRequiredContentWithinBudgets(t *testing.T) {
	pageCounts := map[int]bool{}
	for _, article := range loadDevCorpus(t).Articles {
		content := article.analysis(t, devSourceID)
		facts, required, known := map[string]string{}, []string{}, []string{}
		requiredFacts := map[string]string{}
		for _, unit := range content.Units {
			known = append(known, unit.ID)
			if unit.Priority == "required" {
				required = append(required, unit.ID)
			}
			for _, fact := range unit.Facts {
				facts[fact.ID] = fact.Literal
				if unit.Priority == "required" {
					requiredFacts[fact.ID] = fact.Literal
				}
			}
		}
		directions := SuggestDirections(Analysis{AnalysisContent: content}, article.Brief.Goal)
		if len(article.Outlines) == 0 {
			t.Fatalf("%s has no labelled outline", article.ID)
		}
		for _, outline := range article.Outlines {
			t.Run(outline.ID, func(t *testing.T) {
				pageCounts[len(outline.Pages)] = true
				direction := directionOption(directions, outline.DirectionID)
				if direction == nil {
					t.Fatalf("direction %q is not offered for this article", outline.DirectionID)
				}
				covered, preserved := map[string]bool{}, map[string]bool{}
				for _, page := range outline.Pages {
					copyLength := utf8.RuneCountInString(page.Title)
					for _, section := range page.Sections {
						copyLength += utf8.RuneCountInString(section.Heading) + utf8.RuneCountInString(section.Text)
						if (len(section.UnitIDs) == 0) != (section.Origin == "user") {
							t.Errorf("section %s: copy without a source unit must be marked origin=user, and only that copy", section.ID)
						}
						for _, id := range section.UnitIDs {
							if !slices.Contains(known, id) {
								t.Errorf("section %s references unknown unit %q", section.ID, id)
							}
							covered[id] = true
						}
						for _, id := range section.PreservedFactIDs {
							literal, ok := facts[id]
							if !ok || !strings.Contains(section.Heading+"\n"+section.Text, literal) {
								t.Errorf("section %s must keep the literal of fact %q verbatim", section.ID, id)
							}
							preserved[id] = true
						}
					}
					if copyLength > 1200 {
						t.Errorf("page %s has %d code points of copy, over the 1,200 budget", page.ID, copyLength)
					}
				}
				for _, id := range required {
					if !covered[id] {
						t.Errorf("required unit %q has no place in the outline", id)
					}
				}
				for id := range requiredFacts {
					if !preserved[id] {
						t.Errorf("fact %q of a required unit is not preserved", id)
					}
				}
				omitted := []string{}
				for _, id := range known {
					if !covered[id] {
						omitted = append(omitted, id)
					}
				}
				if !slices.Equal(omitted, outline.OmittedUnitIDs) {
					t.Errorf("omitted units are %v, the outline declares %v", omitted, outline.OmittedUnitIDs)
				}
				pages, err := CompileBatchPrompts(BatchCompileInput{
					Outline: outline.approved(), MainMessage: content.MainMessage, Goal: article.Brief.Goal,
					Audience: article.Brief.Audience, Format: direction.Format, Facts: facts,
				})
				if err != nil || len(pages) != len(outline.Pages) {
					t.Fatalf("the outline does not compile: %v", err)
				}
				for index, page := range pages {
					if utf8.RuneCountInString(page.Prompt) > batchPromptBudget {
						t.Errorf("prompt of %s is over budget", page.PageID)
					}
					for _, section := range outline.Pages[index].Sections {
						for _, id := range section.PreservedFactIDs {
							if !strings.Contains(page.Prompt, facts[id]) {
								t.Errorf("prompt of %s lost fact literal %q", page.PageID, facts[id])
							}
						}
					}
				}
			})
		}
		var count int
		if json.Unmarshal(article.Brief.DesiredPageCount, &count) == nil &&
			!slices.ContainsFunc(article.Outlines, func(o devOutline) bool { return len(o.Pages) == count }) {
			t.Errorf("%s asks for %d pages but has no labelled outline of that size", article.ID, count)
		}
	}
	for _, count := range []int{1, 2, 5} {
		if !pageCounts[count] {
			t.Errorf("the corpus has no labelled outline with %d pages", count)
		}
	}
}

type rubricScore struct {
	Article         string  `json:"article"`
	Mode            string  `json:"mode"`
	Model           string  `json:"model"`
	PromptVersion   string  `json:"promptVersion"`
	RequiredUnits   int     `json:"requiredUnits"`
	UnitsFound      int     `json:"unitsFound"`
	UnitRecall      float64 `json:"unitRecall"`
	RequiredFacts   int     `json:"requiredFacts"`
	FactsFound      int     `json:"factsFound"`
	FactRecall      float64 `json:"factRecall"`
	UngroundedFacts int     `json:"ungroundedFacts"`
}

// scoreAnalysis measures a candidate against the labels: a required unit is
// found when candidate evidence overlaps at least half of its quote, a
// required fact when its literal is kept verbatim. It reports raw numbers and
// decides nothing; meaning is judged by a reviewer.
func scoreAnalysis(t *testing.T, article devArticle, candidate AnalysisContent, metadata ProviderMetadata) rubricScore {
	t.Helper()
	score := rubricScore{Article: article.ID, Mode: metadata.Mode, Model: metadata.Model, PromptVersion: metadata.PromptVersion}
	literals := map[string]bool{}
	for _, unit := range candidate.Units {
		for _, fact := range unit.Facts {
			literals[fact.Literal] = true
			if !strings.Contains(article.Text, fact.Literal) {
				score.UngroundedFacts++
			}
		}
	}
	for _, label := range article.analysis(t, devSourceID).Units {
		if label.Priority != "required" {
			continue
		}
		score.RequiredUnits++
		span, overlap := label.Evidence[0], 0
		for _, unit := range candidate.Units {
			for _, evidence := range unit.Evidence {
				overlap = max(overlap, min(span.End, evidence.End)-max(span.Start, evidence.Start))
			}
		}
		if 2*overlap >= span.End-span.Start {
			score.UnitsFound++
		}
		for _, fact := range label.Facts {
			score.RequiredFacts++
			if literals[fact.Literal] {
				score.FactsFound++
			}
		}
	}
	score.UnitRecall = float64(score.UnitsFound) / float64(score.RequiredUnits)
	if score.RequiredFacts > 0 {
		score.FactRecall = float64(score.FactsFound) / float64(score.RequiredFacts)
	} else {
		score.FactRecall = 1
	}
	return score
}

// The mock provider is scored separately from any real model. Set
// S4_RUBRIC_REPORT to a file path to keep the raw scores as evidence.
func TestDevCorpusMockAnalysisRubric(t *testing.T) {
	scores := []rubricScore{}
	for _, article := range loadDevCorpus(t).Articles {
		content, metadata, err := Analyze(t.Context(), MockAnalysisProvider{}, article.input(devSourceID), nil)
		if err != nil {
			t.Fatalf("%s: %v", article.ID, err)
		}
		score := scoreAnalysis(t, article, content, metadata)
		t.Logf("%+v", score)
		// The mock quotes sentences literally, so it can never invent a fact.
		// Its recall is recorded as measured and is not an acceptance result.
		if score.Mode != "mock" || score.UngroundedFacts != 0 {
			t.Errorf("%s: unexpected mock score %+v", article.ID, score)
		}
		// The labels score perfectly against themselves.
		if self := scoreAnalysis(t, article, article.analysis(t, devSourceID), metadata); self.UnitRecall != 1 || self.FactRecall != 1 || self.UngroundedFacts != 0 {
			t.Errorf("%s: the labels do not score 1.0 against themselves: %+v", article.ID, self)
		}
		scores = append(scores, score)
	}
	if path := os.Getenv("S4_RUBRIC_REPORT"); path != "" {
		data, _ := json.MarshalIndent(scores, "", "  ")
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, append(data, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// The acceptance report prints these versions, so they must be the current ones.
func TestAcceptanceInventoryNamesCurrentVersions(t *testing.T) {
	data, err := os.ReadFile("../../../scripts/verification/s4-acceptance.json")
	if err != nil {
		t.Fatal(err)
	}
	var inventory struct {
		Versions map[string]string `json:"versions"`
	}
	if err := json.Unmarshal(data, &inventory); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"analysisPrompt": AnalysisPromptVersion, "analysisSchema": AnalysisSchemaVersion,
		"directionCatalog": DirectionCatalogVersion, "batchCompiler": BatchCompilerVersion,
	}
	for name, version := range want {
		if inventory.Versions[name] != version {
			t.Errorf("inventory version %s is %q, the code uses %q", name, inventory.Versions[name], version)
		}
	}
	if len(inventory.Versions) != len(want) {
		t.Errorf("inventory lists %d versions, expected %d", len(inventory.Versions), len(want))
	}
}
