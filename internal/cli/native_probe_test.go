package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
)

// Only enable on a trusted runner with an independently verified local binary.
func TestDoctorClaudeNativeRecognition(t *testing.T) {
	expected := os.Getenv("HS_TEST_CLAUDE_SHA256")
	if expected == "" {
		t.Skip("native application probe requires explicit HS_TEST_CLAUDE_SHA256")
	}
	launcher, err := exec.LookPath("claude")
	if err != nil {
		t.Fatal(err)
	}
	base := syntheticHome(t)
	t.Setenv("PATH", filepath.Dir(launcher))
	target := filepath.Join(base, ".claude")
	runSync(t, 0, "--source", "opencode", "--target", "claude-code")
	names, err := probeClaude(target, expected)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(names, "review") {
		t.Fatal("native agent list did not recognize the fixture")
	}
}
