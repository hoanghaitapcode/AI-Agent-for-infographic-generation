package mcp

import (
	"context"
	"slices"
	"strings"
	"testing"
)

func TestLayoutPlannerUsesSourceText(t *testing.T) {
	in := createInput{Title: "Nước sạch", Content: []string{"25% hộ dân", "12 lít/ngày"}, Layout: "auto", IdempotencyKey: "private-key"}
	s := service{integrations: Integrations{PlanJSON: func(ctx context.Context, instruction, data string) (string, error) {
		if _, ok := ctx.Deadline(); !ok || strings.Contains(data, in.IdempotencyKey) || strings.Contains(instruction, in.Title) || !strings.Contains(data, in.Title) {
			t.Fatal("planner input or deadline")
		}
		return `{"layout":"columns","order":[1,0],"illustrationBrief":"Two water drops"}`, nil
	}}}
	plan := s.planDesign(t.Context(), in)
	ordered := plan.ordered(in)
	if plan.Source != "gemini" || ordered.Layout != "columns" || !slices.Equal(ordered.Content, []string{"12 lít/ngày", "25% hộ dân"}) ||
		in.Content[0] != "25% hộ dân" || !strings.HasSuffix(plan.prompt(in), "Two water drops") {
		t.Fatalf("unexpected plan %+v and text %v", plan, ordered.Content)
	}
	in.Layout = "stacked"
	if s.planDesign(t.Context(), in).Layout != "stacked" {
		t.Fatal("explicit layout was overridden")
	}
}

func TestLayoutPlannerFallback(t *testing.T) {
	in := createInput{Title: "Nước sạch", Content: []string{"25%", "12 lít/ngày"}, Layout: "auto"}
	const valid = `{"layout":"columns","order":[0,1],"illustrationBrief":"Water"}`
	for name, raw := range map[string]string{
		"missing provider": "",
		"timeout":          "timeout",
		"bad json":         "not JSON",
		"extra field":      strings.Replace(valid, "{", `{"content":["changed"],`, 1),
		"duplicate member": strings.Replace(valid, "{", `{"order":[0,1],`, 1),
		"unknown layout":   strings.Replace(valid, "columns", "grid", 1),
		"duplicate":        strings.Replace(valid, "0,1", "1,1", 1),
		"missing point":    strings.Replace(valid, "0,1", "1", 1),
		"null":             strings.Replace(valid, "0,1", "null,1", 1),
		"out of range":     strings.Replace(valid, "0,1", "0,2", 1),
		"negative":         strings.Replace(valid, "0,1", "-1,0", 1),
		"blank":            strings.Replace(valid, "Water", "  ", 1),
		"too long":         strings.Replace(valid, "Water", strings.Repeat("ế", 301), 1),
		"newline":          strings.Replace(valid, "Water", `Water\nfall`, 1),
	} {
		t.Run(name, func(t *testing.T) {
			s := service{}
			if raw != "" {
				s.integrations.PlanJSON = func(context.Context, string, string) (string, error) {
					if raw == "timeout" {
						return "", context.DeadlineExceeded
					}
					return raw, nil
				}
			}
			plan := s.planDesign(t.Context(), in)
			if plan.Source != "rules" || plan.Layout != "stacked" || !slices.Equal(plan.Order, []int{0, 1}) || plan.IllustrationBrief != "" {
				t.Fatalf("unsafe plan: %+v", plan)
			}
		})
	}
}
