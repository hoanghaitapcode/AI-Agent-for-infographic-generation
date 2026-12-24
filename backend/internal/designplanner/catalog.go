// Package designplanner computes Studio recommendations without provider or database calls.
package designplanner

import (
	"strings"

	"infocraft.local/api/internal/layouts"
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
