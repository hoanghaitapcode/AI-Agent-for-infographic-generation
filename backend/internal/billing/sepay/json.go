package sepay

import (
	"bytes"
	"encoding/json"
	"strings"
	"unicode/utf8"
)

// ValidJSON enforces an unambiguous JSON document at the payment boundary.
func ValidJSON(data []byte) bool {
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	return utf8.Valid(data) && json.Valid(data) && uniqueJSONValue(d, 0)
}

// Require unique JSON keys before Go's case-insensitive struct matching.
func uniqueJSONValue(d *json.Decoder, depth int) bool {
	if depth > 64 {
		return false
	}
	tok, err := d.Token()
	if err != nil {
		return false
	}
	switch tok {
	case json.Delim('{'):
		seen := map[string]bool{}
		for d.More() {
			tok, err := d.Token()
			name, ok := tok.(string)
			name = strings.ToLower(name)
			if err != nil || !ok || seen[name] || !uniqueJSONValue(d, depth+1) {
				return false
			}
			seen[name] = true
		}
	case json.Delim('['):
		for d.More() {
			if !uniqueJSONValue(d, depth+1) {
				return false
			}
		}
	default:
		return true
	}
	_, err = d.Token()
	return err == nil
}
