// Package layouts defines prompt guidance shared by Studio and planning.
// Layout taxonomy: https://github.com/JimLiu/baoyu-skills/tree/main/skills/baoyu-infographic
package layouts

import (
	_ "embed"
	"encoding/json"
)

//go:embed metadata.json
var data []byte

type Layout struct {
	ID          string `json:"id"`
	VI          string `json:"vi"`
	EN          string `json:"en"`
	Instruction string `json:"instruction"`
}

type metadata struct {
	Layouts  []Layout `json:"layouts"`
	Variants map[string]struct {
		VI          string `json:"vi"`
		Instruction string `json:"instruction"`
	} `json:"variants"`
}

func readMetadata() metadata {
	var m metadata
	if err := json.Unmarshal(data, &m); err != nil {
		panic(err)
	}
	return m
}

var labels = readMetadata()
var Catalog = labels.Layouts

func ForFormat(format string) Layout {
	id := map[string]string{
		"list":       "bento-grid",
		"process":    "linear-progression",
		"timeline":   "winding-roadmap",
		"comparison": "binary-comparison",
		"statistics": "dashboard",
	}[format]
	for _, layout := range Catalog {
		if layout.ID == id {
			return layout
		}
	}
	return Layout{}
}
