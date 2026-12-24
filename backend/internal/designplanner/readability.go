package designplanner

import "infocraft.local/api/internal/layouts"

type Reading struct {
	Level    string `json:"level"`
	Pressure string `json:"pressure"`
	Group    int    `json:"group,omitempty"`
	Score    int    `json:"score"`
}

// Estimate pressure on the tightest region. Do not add a second penalty for
// the same copy via item count, total length and largest group.
func readability(in Input, p Profile, l layouts.LayoutRule, s layouts.StyleRule) Reading {
	budget := l.Characters
	if portrait(in.Aspect) && has("columns radial", l.Shape) {
		budget = budget * 80 / 100
	}
	if in.Aspect == "2.35:1" {
		budget = budget * 85 / 100
	}
	if in.Hero && in.Intent.Hero == "large" && l.Hero {
		budget = budget * 95 / 100
	}
	if s.Legibility == 1 {
		budget = budget * 90 / 100
	} else if s.Legibility == 2 {
		budget = budget * 96 / 100
	}
	load := 0
	r := Reading{Level: "comfortable", Score: 100}
	update := func(value, limit int, why string, group int) {
		ratio := value * 100 / max(1, limit)
		if ratio > load {
			load = ratio
			r.Pressure = why
			r.Group = group
		}
	}
	update(p.Characters, budget, "copy", 0)
	update(p.Items, 24, "items", 0)
	update(p.Count, l.Max, "groups", 0)
	update(in.Title, 72, "title", 0)
	average := (p.Characters - in.Header) / max(1, p.Count)
	for j, g := range in.Groups {
		update(g.LongestItem, 120, "item", j+1)
		update(g.Characters, max(240, budget*3/(2*max(1, p.Count))), "group", j+1)
		if p.Count >= 3 && g.Characters > 180 {
			update(g.Characters, max(180, 2*average), "uneven", j+1)
		}
	}
	switch {
	case load > 125:
		r.Level, r.Score = "overloaded", 25
	case load > 100:
		r.Level, r.Score = "tight", 60
	case load > 70:
		r.Level, r.Score = "balanced", 90
	}
	if load <= 100 {
		r.Pressure = ""
		r.Group = 0
	}
	return r
}
