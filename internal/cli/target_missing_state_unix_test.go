//go:build darwin || linux

package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestRestrictedInspectionDoesNotCreateMissingState(t *testing.T) {
	base := t.TempDir()
	source, target, stateDir := filepath.Join(base, "source"), filepath.Join(base, "target"), filepath.Join(base, "missing-state")
	for _, dir := range []string{filepath.Join(source, "skills", "example"), filepath.Join(source, "agents"), filepath.Join(target, "skills"), filepath.Join(target, "agents")} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(source, "opencode.json"), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "skills", "example", "SKILL.md"), []byte("---\ndescription: Example\n---\nBody\n"), 0600); err != nil {
		t.Fatal(err)
	}
	before := snapshot(t, base)
	var out, stderr bytes.Buffer
	args := []string{"--dry-run", "--source-root", source, "--state-dir", stateDir, "--inspect-target", "claude-code", "--target-root", target, "--report"}
	if code := Run(args, &out, &stderr); code != 0 {
		t.Fatalf("exit %d: %s %s", code, &out, &stderr)
	}
	var report preview
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if report.TargetInspection == nil || report.TargetInspection.ReadyForApply || report.TargetInspection.ManifestGeneration != "absent" || !strings.Contains(strings.Join(report.TargetInspection.Warnings, " "), "state directory is absent") {
		t.Fatalf("report %+v", report)
	}
	var repeated, repeatedErr bytes.Buffer
	if code := Run(args, &repeated, &repeatedErr); code != 0 || repeated.String() != out.String() {
		t.Fatalf("nondeterministic repeat exit %d: %s", code, &repeatedErr)
	}
	if after := snapshot(t, base); !reflect.DeepEqual(before, after) {
		t.Fatalf("fixture changed: %v", after)
	}
	if _, err := os.Lstat(stateDir); !os.IsNotExist(err) {
		t.Fatalf("state directory created: %v", err)
	}
}
