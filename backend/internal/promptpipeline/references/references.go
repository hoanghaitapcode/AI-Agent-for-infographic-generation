// Package references embeds InfoCraft instructions for analysis and image generation.
package references

import _ "embed"

//go:embed analysis-framework.md
var analysisFramework string

//go:embed structured-content-template.md
var structuredContentTemplate string

func AnalysisFramework() string         { return analysisFramework }
func StructuredContentTemplate() string { return structuredContentTemplate }

//go:embed base-prompt.md
var basePrompt string

func BasePrompt() string { return basePrompt }
