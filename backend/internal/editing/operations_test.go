package editing

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
)

func operationFixture(t *testing.T) Spec {
	t.Helper()
	raw, err := os.ReadFile("../../../docs/contracts/fixtures/document-example.json")
	if err != nil {
		t.Fatal(err)
	}
	spec, err := Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return spec
}

func operationRequest(text string) EditRequest {
	return EditRequest{1, "title-01", []EditOperation{{"replace_text", "title-01", &text}}}
}

func TestApplyOperationPreservesScopeAndInput(t *testing.T) {
	for _, text := range []string{"Tiêu đề mới", "", strings.Repeat("🌱", 5000)} {
		current := operationFixture(t)
		before, _ := json.Marshal(current)
		next, diff, err := ApplyToSpec(current, operationRequest(text))
		if err != nil {
			t.Fatal(err)
		}
		if diff.TargetID != "title-01" || diff.Field != "text" || diff.Before != current.Elements[0]["text"] || diff.After != text {
			t.Fatal(diff)
		}
		if next.Elements[0]["text"] != text {
			t.Fatal("text not applied")
		}
		inputAfter, _ := json.Marshal(current)
		if string(inputAfter) != string(before) {
			t.Fatal("mutated input")
		}
		next.Elements[0]["text"] = current.Elements[0]["text"]
		if !reflect.DeepEqual(current, next) {
			t.Fatal("changed outside target text")
		}
	}
}

func TestApplyOperationRejectsInvalidInput(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*Spec, *EditRequest)
	}{
		{"missing target", func(_ *Spec, r *EditRequest) { r.TargetID = "absent"; r.Operations[0].TargetID = "absent" }},
		{"shape", func(_ *Spec, r *EditRequest) { r.TargetID = "panel-01"; r.Operations[0].TargetID = r.TargetID }},
		{"image", func(_ *Spec, r *EditRequest) { r.TargetID = "illustration-01"; r.Operations[0].TargetID = r.TargetID }},
		{"locked", func(s *Spec, _ *EditRequest) { s.Elements[0]["locks"].(map[string]any)["content"] = true }},
		{"scope", func(_ *Spec, r *EditRequest) { r.Operations[0].TargetID = "another" }},
		{"type", func(_ *Spec, r *EditRequest) { r.Operations[0].Type = "replace_layout" }},
		{"too many", func(_ *Spec, r *EditRequest) { r.Operations = append(r.Operations, r.Operations[0]) }},
		{"empty ops", func(_ *Spec, r *EditRequest) { r.Operations = nil }},
		{"missing text", func(_ *Spec, r *EditRequest) { r.Operations[0].Text = nil }},
		{"NUL", func(_ *Spec, r *EditRequest) { text := "bad\x00"; r.Operations[0].Text = &text }},
		{"too long", func(_ *Spec, r *EditRequest) { text := strings.Repeat("🌱", 5001); r.Operations[0].Text = &text }},
		{"zero revision", func(_ *Spec, r *EditRequest) { r.BaseRevision = 0 }},
		{"stale", func(s *Spec, _ *EditRequest) { s.Revision = 2 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			spec, req := operationFixture(t), operationRequest("Updated")
			tc.change(&spec, &req)
			before, _ := json.Marshal(spec)
			if _, _, err := ApplyToSpec(spec, req); err == nil {
				t.Fatal("accepted invalid operation")
			}
			after, _ := json.Marshal(spec)
			if string(before) != string(after) {
				t.Fatal("failure mutated input")
			}
		})
	}
}
