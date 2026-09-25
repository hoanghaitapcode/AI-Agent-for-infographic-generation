package generation

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"text/template"
)

func RenderSVG(infographicType string, data TemplateData) (string, error) {
	if infographicType == "" {
		infographicType = "process"
	}

	cwd, _ := os.Getwd()
	// path depends on where it's executed, typically backend/
	tmplPath := filepath.Join(cwd, "internal", "generation", "templates", fmt.Sprintf("%s.svg.tmpl", infographicType))
	
	if _, err := os.Stat(tmplPath); os.IsNotExist(err) {
		// Fallback for tests if needed or default
		tmplPath = filepath.Join(cwd, "..", "internal", "generation", "templates", fmt.Sprintf("%s.svg.tmpl", infographicType))
		if _, err := os.Stat(tmplPath); os.IsNotExist(err) {
			return "", fmt.Errorf("template for type %s not found", infographicType)
		}
	}

	tmpl, err := template.ParseFiles(tmplPath)
	if err != nil {
		return "", err
	}

	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		return "", err
	}

	return buf.String(), nil
}
