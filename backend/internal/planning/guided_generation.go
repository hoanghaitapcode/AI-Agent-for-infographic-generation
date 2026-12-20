package planning

import (
	"infocraft.local/api/internal/images/imagebilling"
	"infocraft.local/api/internal/layouts"
	"infocraft.local/api/internal/promptpipeline"
)

// The same immutable choices travel with every page, including retries.
type guidedChoices struct {
	Design   *layouts.Selection `json:"design,omitempty"`
	Settings *guidedSettings    `json:"settings,omitempty"`
}

type guidedSettings struct {
	AspectRatio string `json:"aspectRatio"`
	Resolution  string `json:"resolution"`
	Quality     string `json:"quality"`
}

type pageSnapshot struct {
	promptpipeline.PromptDesign
	guidedChoices
}

func (s guidedSettings) options(billing *imagebilling.Selection, series bool) (size, quality string, err error) {
	invalid := invalidRequest("Choose a supported aspect ratio, resolution and quality for this provider.")
	if billing != nil && billing.Provider == imagebilling.Gemini {
		// Gemini uses the aspect ratio in the prompt only.
		if s != (guidedSettings{"2:3", "auto", "auto"}) {
			return "", "", invalid
		}
		return "", "", nil
	}
	if series && s != (guidedSettings{"2:3", "1k", "low"}) {
		return "", "", invalid
	}
	if s.Resolution != "1k" || (s.Quality != "low" && s.Quality != "medium" && s.Quality != "high") {
		return "", "", invalid
	}
	switch s.AspectRatio {
	case "1:1":
		size = "1024x1024"
	case "2:3":
		size = "1024x1536"
	case "3:2":
		size = "1536x1024"
	default:
		return "", "", invalid
	}
	return size, s.Quality, nil
}
