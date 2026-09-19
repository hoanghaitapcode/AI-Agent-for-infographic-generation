package editing

import (
	"bytes"
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

func fixture(t *testing.T) []byte {
	t.Helper()
	raw, err := os.ReadFile("../../../docs/contracts/fixtures/document-example.json")
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestPublishedSchemaMatchesRuntime(t *testing.T) {
	raw, err := os.ReadFile("../../../docs/contracts/schemas/document-spec.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	var published, runtime any
	if err := json.Unmarshal(raw, &published); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(schemaBytes, &runtime); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(published, runtime) {
		t.Fatal("runtime schema differs from published DocumentSpec")
	}
}

func TestParseDocumentSpec(t *testing.T) {
	if _, err := Parse(fixture(t)); err != nil {
		t.Fatalf("published fixture is invalid: %v", err)
	}
	for _, test := range []struct {
		name string
		edit func(map[string]any)
	}{
		{"missing canvas", func(d map[string]any) { delete(d, "canvas") }},
		{"null elements", func(d map[string]any) { d["elements"] = nil }},
		{"unknown field", func(d map[string]any) { d["surprise"] = true }},
		{"wrong schema version", func(d map[string]any) { d["schemaVersion"] = 2 }},
		{"invalid uuid", func(d map[string]any) { d["documentId"] = "bad" }},
		{"nil uuid", func(d map[string]any) { d["documentId"] = "00000000-0000-0000-0000-000000000000" }},
		{"revision overflow", func(d map[string]any) { d["revision"] = float64(2147483648) }},
		{"fraction revision", func(d map[string]any) { d["revision"] = 1.5 }},
		{"negative canvas", func(d map[string]any) { d["canvas"].(map[string]any)["width"] = -1 }},
		{"huge canvas", func(d map[string]any) { d["canvas"].(map[string]any)["height"] = 8193 }},
		{"duplicate ids", func(d map[string]any) {
			es := d["elements"].([]any)
			es[1].(map[string]any)["id"] = es[0].(map[string]any)["id"]
		}},
		{"zero width", func(d map[string]any) {
			d["elements"].([]any)[0].(map[string]any)["frame"].(map[string]any)["width"] = 0
		}},
		{"invalid color", func(d map[string]any) {
			d["elements"].([]any)[0].(map[string]any)["style"].(map[string]any)["color"] = "red"
		}},
		{"invalid kind", func(d map[string]any) { d["elements"].([]any)[0].(map[string]any)["kind"] = "video" }},
		{"missing text", func(d map[string]any) { delete(d["elements"].([]any)[0].(map[string]any), "text") }},
		{"foreign element field", func(d map[string]any) { d["elements"].([]any)[0].(map[string]any)["assetId"] = nil }},
		{"missing lock", func(d map[string]any) {
			delete(d["elements"].([]any)[0].(map[string]any)["locks"].(map[string]any), "size")
		}},
		{"invalid asset uuid", func(d map[string]any) { d["elements"].([]any)[2].(map[string]any)["assetId"] = "bad" }},
		{"NUL string", func(d map[string]any) { d["elements"].([]any)[0].(map[string]any)["text"] = "hello\x00world" }},
		{"too many elements", func(d map[string]any) {
			es := d["elements"].([]any)
			for len(es) <= 500 {
				es = append(es, es[0])
			}
			d["elements"] = es
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			var d map[string]any
			if err := json.Unmarshal(fixture(t), &d); err != nil {
				t.Fatal(err)
			}
			test.edit(d)
			raw, err := json.Marshal(d)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := Parse(raw); err == nil {
				t.Fatal("accepted invalid document")
			}
		})
	}
	for _, raw := range [][]byte{[]byte(`{}`), []byte(`null`), []byte(`{"revision":1e400}`), {0xff}} {
		if _, err := Parse(raw); err == nil {
			t.Fatalf("accepted %q", raw)
		}
	}
	decimal := bytes.Replace(fixture(t), []byte(`"revision": 1`), []byte(`"revision": 1.0`), 1)
	if _, err := Parse(decimal); err != nil {
		t.Fatalf("integer written as decimal must be accepted: %v", err)
	}
}

func TestLocks(t *testing.T) {
	for _, test := range []struct {
		name, lock string
		edit       func(*Spec)
		allowed    bool
	}{
		{"position x", "position", func(s *Spec) { s.Elements[0]["frame"].(map[string]any)["x"] = float64(900) }, false},
		{"position rotation", "position", func(s *Spec) { s.Elements[0]["frame"].(map[string]any)["rotation"] = float64(45) }, false},
		{"size", "size", func(s *Spec) { s.Elements[0]["frame"].(map[string]any)["width"] = float64(900) }, false},
		{"text", "content", func(s *Spec) { s.Elements[0]["text"] = "changed" }, false},
		{"style", "content", func(s *Spec) { s.Elements[0]["style"].(map[string]any)["color"] = "#000000" }, false},
		{"opacity", "content", func(s *Spec) { s.Elements[0]["frame"].(map[string]any)["opacity"] = float64(.5) }, false},
		{"theme", "content", func(s *Spec) { s.Theme["fontFamily"] = "Other" }, false},
		{"canvas", "position", func(s *Spec) { s.Canvas["width"] = float64(2000) }, false},
		{"deletion", "size", func(s *Spec) { s.Elements = s.Elements[1:] }, false},
		{"reorder", "content", func(s *Spec) { s.Elements[0], s.Elements[1] = s.Elements[1], s.Elements[0] }, false},
		{"unlock with edit", "content", func(s *Spec) {
			s.Elements[0]["locks"].(map[string]any)["content"] = false
			s.Elements[0]["text"] = "changed"
		}, false},
		{"unlock only", "content", func(s *Spec) { s.Elements[0]["locks"].(map[string]any)["content"] = false }, true},
		{"independent text edit", "position", func(s *Spec) { s.Elements[0]["text"] = "changed" }, true},
		{"default rotation", "position", func(s *Spec) { delete(s.Elements[0]["frame"].(map[string]any), "rotation") }, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			before, err := Parse(fixture(t))
			if err != nil {
				t.Fatal(err)
			}
			before.Elements[0]["locks"].(map[string]any)[test.lock] = true
			raw, err := json.Marshal(before)
			if err != nil {
				t.Fatal(err)
			}
			after, err := Parse(raw)
			if err != nil {
				t.Fatal(err)
			}
			test.edit(&after)
			err = ValidateLocks(before, after)
			if (err == nil) != test.allowed {
				t.Fatalf("allowed=%v error=%v", test.allowed, err)
			}
		})
	}
}
