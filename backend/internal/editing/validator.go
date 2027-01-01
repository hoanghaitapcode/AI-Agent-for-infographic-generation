package editing

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"unicode/utf8"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

// Runtime mirror of docs/contracts/schemas/document-spec.schema.json.
// A test checks equality so the published and embedded contracts cannot drift.
//
//go:embed document-spec.schema.json
var schemaBytes []byte

var documentSchema = compileSchema()

func compileSchema() *jsonschema.Schema {
	var source any
	if err := json.Unmarshal(schemaBytes, &source); err != nil {
		panic(err)
	}
	compiler := jsonschema.NewCompiler()
	compiler.AssertFormat()
	const uri = "https://infocraft.local/schemas/document-spec-v1.json"
	if err := compiler.AddResource(uri, source); err != nil {
		panic(err)
	}
	schema, err := compiler.Compile(uri)
	if err != nil {
		panic(err)
	}
	return schema
}

func Parse(raw []byte) (Spec, error) {
	var value any
	if !utf8.Valid(raw) || json.Unmarshal(raw, &value) != nil {
		return Spec{}, &InvalidDocument{"Document must be valid UTF-8 JSON."}
	}
	if err := documentSchema.Validate(value); err != nil {
		return Spec{}, &InvalidDocument{"Document does not match DocumentSpec v1."}
	}
	if hasNUL(value) {
		return Spec{}, &InvalidDocument{"Document strings cannot contain NUL characters."}
	}
	// Normalize equivalent JSON numbers (e.g. 1.0) before decoding integer fields.
	normalized, err := json.Marshal(value)
	if err != nil {
		return Spec{}, &InvalidDocument{"Document contains an invalid number."}
	}
	var spec Spec
	if err := json.Unmarshal(normalized, &spec); err != nil || spec.DocumentID.Bytes == [16]byte{} {
		return Spec{}, &InvalidDocument{"Invalid document ID or revision outside the supported integer range."}
	}
	seen := make(map[string]bool, len(spec.Elements))
	for _, element := range spec.Elements {
		id := element["id"].(string)
		if seen[id] {
			return Spec{}, &InvalidDocument{fmt.Sprintf("Duplicate element ID: %s.", id)}
		}
		seen[id] = true
	}
	return spec, nil
}

func hasNUL(value any) bool {
	switch v := value.(type) {
	case string:
		return strings.ContainsRune(v, 0)
	case []any:
		for _, item := range v {
			if hasNUL(item) {
				return true
			}
		}
	case map[string]any:
		for key, item := range v {
			if strings.ContainsRune(key, 0) || hasNUL(item) {
				return true
			}
		}
	}
	return false
}

// ValidateLocks applies the previously saved locks. Unlocking and modifying a
// protected value requires separate saves, so a single PUT cannot bypass locks.
func ValidateLocks(previous, next Spec) error {
	positions := make(map[string]int, len(next.Elements))
	for index, element := range next.Elements {
		positions[element["id"].(string)] = index
	}
	for index, old := range previous.Elements {
		locks := old["locks"].(map[string]any)
		position, size, content := locks["position"].(bool), locks["size"].(bool), locks["content"].(bool)
		if !position && !size && !content {
			continue
		}
		id := old["id"].(string)
		violation := &InvalidDocument{fmt.Sprintf("Element %s has locked properties; unlock and save before editing them.", id)}
		nextIndex, exists := positions[id]
		if !exists || nextIndex != index {
			return violation
		}
		updated := next.Elements[nextIndex]
		if old["kind"] != updated["kind"] || !reflect.DeepEqual(previous.Canvas, next.Canvas) {
			return violation
		}
		beforeFrame, afterFrame := old["frame"].(map[string]any), updated["frame"].(map[string]any)
		if position && (beforeFrame["x"] != afterFrame["x"] || beforeFrame["y"] != afterFrame["y"] || frameValue(beforeFrame, "rotation", 0) != frameValue(afterFrame, "rotation", 0)) {
			return violation
		}
		if size && (beforeFrame["width"] != afterFrame["width"] || beforeFrame["height"] != afterFrame["height"]) {
			return violation
		}
		if content {
			if !reflect.DeepEqual(previous.Theme, next.Theme) || frameValue(beforeFrame, "opacity", 1) != frameValue(afterFrame, "opacity", 1) {
				return violation
			}
			if !sameLockedContent(old, updated) {
				return violation
			}
		}
	}
	return nil
}

func sameLockedContent(old, updated map[string]any) bool {
	for _, field := range []string{textField, "role", "style", "shapeType", "assetId", "imageVersionId", "fit", "altText"} {
		if !reflect.DeepEqual(old[field], updated[field]) {
			return false
		}
	}
	return true
}

func frameValue(frame map[string]any, key string, fallback float64) any {
	if value, ok := frame[key]; ok {
		return value
	}
	return fallback
}
