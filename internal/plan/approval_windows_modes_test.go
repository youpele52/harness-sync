package plan

import (
	"path/filepath"
	"testing"
)

func TestApprovalIDBindsWindowsFallbackEvidence(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "target")
	capability := WindowsLinkEvidence{Status: "unavailable", Verified: true, DestinationRoot: target, Evidence: "fixture restricted-user check"}
	mode, err := PreviewWindowsSkillMode(capability)
	if err != nil {
		t.Fatal(err)
	}
	input := ApprovalInput{Source: "opencode", SourceRoot: filepath.Join(root, "source"), SourceRootIdentity: "fixture", ManifestGeneration: "absent", Destinations: []Entry{{Path: target, Value: "fixture-target"}}, WindowsSkillModes: []WindowsSkillMode{mode}}
	before, err := ApprovalID(input)
	if err != nil {
		t.Fatal(err)
	}
	changed := mode
	changed.Capability.Evidence = "different fixture check"
	input.WindowsSkillModes = []WindowsSkillMode{changed}
	after, err := ApprovalID(input)
	if err != nil || before == after {
		t.Fatalf("capability evidence not bound: %v", err)
	}
	changed.Capability.Verified = false
	input.WindowsSkillModes = []WindowsSkillMode{changed}
	if _, err := ApprovalID(input); err == nil {
		t.Fatal("unverified fallback accepted")
	}
	input.WindowsSkillModes = []WindowsSkillMode{mode}
	input.Destinations = nil
	if _, err := ApprovalID(input); err == nil {
		t.Fatal("unbound fallback destination accepted")
	}
}
