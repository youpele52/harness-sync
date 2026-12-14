package plan

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestWindowsCopyModeRequiresVerifiedLinkUnavailability(t *testing.T) {
	root := filepath.Join(t.TempDir(), "skills")
	for _, capability := range []WindowsLinkEvidence{
		{Status: "unknown", DestinationRoot: root},
		{Status: "unavailable", DestinationRoot: root, Evidence: "fixture"},
		{Status: "available", DestinationRoot: root, Evidence: "fixture"},
	} {
		result, err := PreviewWindowsSkillMode(capability)
		if err != nil || result.Mode != "blocked" || result.ReadyForApply {
			t.Fatalf("unverified capability %+v: %+v %v", capability, result, err)
		}
	}
	copyMode, err := PreviewWindowsSkillMode(WindowsLinkEvidence{Status: "unavailable", Verified: true, DestinationRoot: root, Evidence: "fixture probe"})
	if err != nil || copyMode.Mode != "copy" || copyMode.ReadyForApply || !strings.Contains(copyMode.Reason, "next sync") {
		t.Fatalf("copy %+v: %v", copyMode, err)
	}
	linkMode, err := PreviewWindowsSkillMode(WindowsLinkEvidence{Status: "available", Verified: true, DestinationRoot: root, Evidence: "fixture probe"})
	if err != nil || linkMode.Mode != "link" || linkMode.ReadyForApply {
		t.Fatalf("link %+v: %v", linkMode, err)
	}
	if _, err := PreviewWindowsSkillMode(WindowsLinkEvidence{Status: "unknown", Verified: true, DestinationRoot: root}); err == nil {
		t.Fatal("verified unknown accepted")
	}
}
