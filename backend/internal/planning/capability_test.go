package planning

import (
	"slices"
	"testing"
)

// The capability contract must advertise both source kinds S4-01a/01b support.
func TestCapabilitySourceKindsIncludeTextAndURL(t *testing.T) {
	service := NewService(nil, true, MockAnalysisProvider{})
	capability := service.capability()
	if !slices.Equal(capability.SourceKinds, []string{"text", "url"}) {
		t.Fatalf("SourceKinds = %v, want [text url]", capability.SourceKinds)
	}
	if capability.SchemaVersion != 1 {
		t.Fatalf("SchemaVersion = %d, want 1", capability.SchemaVersion)
	}
	if capability.TextProviderMode != "mock" {
		t.Fatalf("TextProviderMode = %q, want mock", capability.TextProviderMode)
	}
}
