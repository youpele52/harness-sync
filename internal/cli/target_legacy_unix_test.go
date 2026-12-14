//go:build darwin || linux

package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDevinTargetInspectionRejectsLegacyRoots(t *testing.T) {
	base := t.TempDir()
	source, stateDir, legacy := filepath.Join(base, "source"), filepath.Join(base, "state"), filepath.Join(base, ".codeium", "windsurf")
	for _, dir := range []string{filepath.Join(source, "skills"), filepath.Join(source, "agents"), stateDir, legacy} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(source, "opencode.json"), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	var out, stderr bytes.Buffer
	args := []string{"--dry-run", "--source-root", source, "--state-dir", stateDir, "--inspect-target", "devin-local", "--target-root", legacy, "--report"}
	if code := Run(args, &out, &stderr); code != 3 || !strings.Contains(out.String(), "legacy Windsurf/Cascade roots are excluded") {
		t.Fatalf("exit %d: %s %s", code, &out, &stderr)
	}
}
