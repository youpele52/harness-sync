//go:build darwin || linux

package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestRestrictedInspectionReportsMissingParentsWithoutCreating(t *testing.T) {
	base := t.TempDir()
	source, target, stateDir := filepath.Join(base, "source"), filepath.Join(base, "target"), filepath.Join(base, "state")
	for _, dir := range []string{filepath.Join(source, "skills", "example"), filepath.Join(source, "agents"), target, stateDir} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	for name, content := range map[string]string{filepath.Join(source, "opencode.json"): `{}`, filepath.Join(source, "skills", "example", "SKILL.md"): "---\ndescription: Example\n---\nBody\n", filepath.Join(source, "agents", "review.md"): "---\ndescription: Review\n---\nBody\n"} {
		if err := os.WriteFile(name, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	before := snapshot(t, base)
	args := []string{"--dry-run", "--source-root", source, "--state-dir", stateDir, "--inspect-target", "claude-code", "--target-root", target, "--report"}
	var out, stderr bytes.Buffer
	if code := Run(args, &out, &stderr); code != 0 {
		t.Fatalf("exit %d: %s %s", code, &out, &stderr)
	}
	var result preview
	if err := json.Unmarshal(out.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.TargetInspection == nil || result.TargetInspection.ReadyForApply || len(result.TargetInspection.Directories) != 2 || len(result.TargetInspection.Intents.Operations) != 2 {
		t.Fatalf("report %+v", result)
	}
	if dirs, err := result.TargetInspection.ReadyDirectories(); err == nil || len(dirs) != 0 {
		t.Fatal("incomplete inspection authorized directories")
	}
	if after := snapshot(t, base); !reflect.DeepEqual(before, after) {
		t.Fatalf("fixture changed: %v", after)
	}
	args[0] = "--status"
	out.Reset()
	stderr.Reset()
	if code := Run(args, &out, &stderr); code != 3 {
		t.Fatalf("status exit %d: %s %s", code, &out, &stderr)
	}
}
