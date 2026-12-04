package imagebilling

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestSelection(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want Selection
	}{
		{`{"source":"platform"}`, Selection{Source: Platform}},
		{`{"source":"user","provider":"openai","credentialId":"key-1"}`, Selection{Source: User, Provider: OpenAI, CredentialID: "key-1"}},
		{`{"source":"user","provider":"gemini","credentialId":"key-2"}`, Selection{Source: User, Provider: Gemini, CredentialID: "key-2"}},
		{`{"source":"user","provider":"gpti2","credentialId":"key-3"}`, Selection{Source: User, Provider: GPTi2, CredentialID: "key-3"}},
	} {
		var got Selection
		if err := json.Unmarshal([]byte(tc.in), &got); err != nil || got != tc.want {
			t.Fatalf("%#v, %v", got, err)
		}
	}
	if got, err := Normalize(nil); err != nil || got != (Selection{Source: Platform}) {
		t.Fatalf("%#v, %v", got, err)
	}
}

func TestInvalidSelectionRedacts(t *testing.T) {
	for _, input := range []string{
		`null`, `{}`, `[]`, `{"source":"platform","credentialId":""}`,
		`{"source":"user","provider":"openai"}`,
		`{"source":"user","provider":"other","credentialId":"key"}`,
		`{"source":"user","provider":"openai","credentialId":"key with spaces"}`,
		`{"source":"platform","source":"user","provider":"openai","credentialId":"key"}`,
		`{"source":"platform","apiKey":"fake-secret"}`,
	} {
		var got Selection
		err := json.Unmarshal([]byte(input), &got)
		if !errors.Is(err, ErrInvalidSelection) || strings.Contains(err.Error(), "fake-secret") {
			t.Fatalf("wanted safe validation error for test case: %v", err)
		}
	}
}
