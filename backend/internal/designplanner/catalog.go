// Package designplanner computes Studio recommendations without provider or database calls.
package designplanner

import (
	"strings"

	"infocraft.local/api/internal/layouts"
)

const (
	intentAuto          = "auto"
	intentOverview      = "overview"
	intentGeneral       = "general"
	structureComparison = "comparison"
	structureCycle      = "cycle"
	structureTimeline   = "timeline"
	structureSequence   = "sequence"
	titleOnly           = "title"
	kindProcess         = "process"
)

func has(tags, value string) bool {
	return value != "" && strings.Contains(" "+tags+" ", " "+value+" ")
}

// The same vocabulary constrains Gemini and validates drafts restored from JSON.
var Vocabulary = layouts.Vocabulary

type Intent struct {
	Domain    string `json:"domain"`
	Audience  string `json:"audience"`
	Purpose   string `json:"purpose"`
	Tone      string `json:"tone"`
	Structure string `json:"structure"`
	Visual    string `json:"visual"`
	Hero      string `json:"hero"`
	Palette   string `json:"palette"`
}

func (i Intent) Valid() bool {
	for k, v := range map[string]string{"domain": i.Domain, "audience": i.Audience, "purpose": i.Purpose, "tone": i.Tone, "structure": i.Structure, "visual": i.Visual, "hero": i.Hero, "palette": i.Palette} {
		if !has(Vocabulary[k], v) || strings.Contains(v, " ") {
			return false
		}
	}
	return true
}

// ContentIntent maps editorial classifications to local defaults. A chosen
// style or layout remains authoritative in Compose.
func ContentIntent(structure, domain, reader, purpose string) Intent {
	i := Intent{Structure: structure, Domain: domain, Audience: reader, Purpose: purpose, Tone: "neutral", Visual: "graphic", Palette: intentAuto, Hero: heroSmall}
	if structure == "" {
		i.Structure = intentOverview
	}
	if domain == "" {
		i.Domain = intentGeneral
	}
	if reader == "" {
		i.Audience = intentGeneral
	}
	if purpose == "" {
		i.Purpose = intentOverview
	}
	switch reader {
	case "children":
		i.Tone = "playful"
		i.Visual = "character"
	case "students":
		i.Tone = "friendly"
	case "experts", "professionals":
		i.Tone = "professional"
	}
	if has("components comparison sequence cycle timeline", structure) {
		i.Visual = "diagram"
	}
	return i
}
