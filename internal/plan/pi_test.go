package plan

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestPiAgentPreviewSafeDefaultAndPreparation(t *testing.T) {
	destination := filepath.Join(t.TempDir(), "agents")
	for _, capability := range []PiCapability{
		{},
		{Status: "not_found_in_checked_locations", CheckedScope: "user settings"},
		{Status: "unverified", ExtensionVersion: "unknown", CheckedScope: "custom root"},
		{Status: "unsupported", ExtensionVersion: "old", CheckedScope: "user settings", Evidence: "fixture incompatibility"},
	} {
		for _, prepare := range []bool{false, true} {
			result, err := PreviewPiAgents(capability, prepare, destination, []string{"zeta", "alpha"})
			if err != nil {
				t.Fatal(err)
			}
			want := "skipped"
			if prepare {
				want = "prepare_unverified"
			}
			if result.Status != want || result.Agents[0] != "alpha" || !strings.Contains(result.Reason, "extension not verified") {
				t.Fatalf("result: %+v", result)
			}
			guidance := strings.Join(result.SetupGuidance, " ")
			if !strings.Contains(guidance, "pi-subagents") || !strings.Contains(guidance, "separately opt-in") || !strings.Contains(guidance, "isolated fixture") {
				t.Fatalf("missing setup guidance: %+v", result)
			}
			if prepare && !strings.Contains(result.Reason, "does not verify loading or delegation") {
				t.Fatalf("missing warning: %+v", result)
			}
		}
	}
}

func TestPiAgentPreviewRequiresRecognitionEvidence(t *testing.T) {
	destination := filepath.Join(t.TempDir(), "agents")
	capability := PiCapability{Status: "verified"}
	if _, err := PreviewPiAgents(capability, false, destination, nil); err == nil {
		t.Fatal("unproven verification accepted")
	}
	capability = PiCapability{Status: "verified", PiVersion: "fixture", ExtensionVersion: "fixture", Platform: "fixture", CheckedScope: "fixture", Evidence: "recognition fixture"}
	result, err := PreviewPiAgents(capability, false, destination, []string{"agent"})
	if err != nil || result.Status != "verified" {
		t.Fatalf("result %+v: %v", result, err)
	}
	if _, err := PreviewPiAgents(PiCapability{Status: "not_found_in_checked_locations"}, false, destination, nil); err == nil {
		t.Fatal("not-found without scope accepted")
	}
}
