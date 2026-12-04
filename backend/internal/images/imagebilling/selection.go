// Package imagebilling validates the public imageBilling selection.
package imagebilling

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strings"
)

type Source string
type Provider string

const (
	Platform Source   = "platform"
	User     Source   = "user"
	GPTi2    Provider = "gpti2"
	OpenAI   Provider = "openai"
	Gemini   Provider = "gemini"
)

// Selection identifies a billing source. It never carries the API key.
type Selection struct {
	Source       Source   `json:"source"`
	Provider     Provider `json:"provider,omitempty"`
	CredentialID string   `json:"credentialId,omitempty"`
}

var ErrInvalidSelection = errors.New("invalid image billing selection")

// Normalize defaults a missing request field to platform billing, not a
// present but invalid choice. Owner, availability and revocation checks are
// separate and must run before a new job dispatch.
func Normalize(request *Selection) (Selection, error) {
	if request == nil {
		return Selection{Source: Platform}, nil
	}
	switch request.Source {
	case Platform:
		if request.Provider == "" && request.CredentialID == "" {
			return *request, nil
		}
	case User:
		if request.Provider != GPTi2 && request.Provider != OpenAI && request.Provider != Gemini {
			break
		}
		if id := request.CredentialID; id != "" && len(id) <= 128 && !strings.ContainsAny(id, " \t\r\n") {
			return *request, nil
		}
	}
	return Selection{}, ErrInvalidSelection
}

// UnmarshalJSON rejects unknown fields and duplicate keys, so ambiguous input
// or a raw API key cannot enter the job payload through this object.
func (s *Selection) UnmarshalJSON(data []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	open, err := decoder.Token()
	if err != nil || open != json.Delim('{') {
		return ErrInvalidSelection
	}
	var next Selection
	seen := map[string]bool{}
	for decoder.More() {
		token, err := decoder.Token()
		key, ok := token.(string)
		if err != nil || !ok || seen[key] {
			return ErrInvalidSelection
		}
		seen[key] = true
		value, err := decoder.Token()
		str, ok := value.(string)
		if err != nil || !ok {
			return ErrInvalidSelection
		}
		switch key {
		case "source":
			next.Source = Source(str)
		case "provider":
			next.Provider = Provider(str)
		case "credentialId":
			next.CredentialID = str
		default:
			return ErrInvalidSelection
		}
	}
	close, err := decoder.Token()
	if err != nil || close != json.Delim('}') {
		return ErrInvalidSelection
	}
	if _, err := decoder.Token(); err != io.EOF {
		return ErrInvalidSelection
	}
	if next.Source == Platform && (seen["provider"] || seen["credentialId"]) {
		return ErrInvalidSelection
	}
	normalized, err := Normalize(&next)
	if err != nil {
		return err
	}
	*s = normalized
	return nil
}
