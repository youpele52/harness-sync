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

func TestJSONCSourcePreviewDoesNotWrite(t *testing.T) {
	base := t.TempDir()
	source, target, stateDir := filepath.Join(base, "source"), filepath.Join(base, "target"), filepath.Join(base, "state")
	for _, dir := range []string{filepath.Join(source, "skills", "portable"), filepath.Join(source, "agents"), target} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	for file, contents := range map[string]string{
		filepath.Join(source, "opencode.jsonc"):                 "{ // comment\n \"agent\": {}\n}\n",
		filepath.Join(source, "skills", "portable", "SKILL.md"): "---\ndescription: Portable\n---\nBody\n",
	} {
		if err := os.WriteFile(file, []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
	}
	before := snapshot(t, base)
	var out, stderr bytes.Buffer
	args := []string{"--dry-run", "--source-root", source, "--state-dir", stateDir, "--inspect-target", "claude-code", "--target-root", target, "--report"}
	if code := Run(args, &out, &stderr); code != 0 {
		t.Fatalf("exit %d: %s %s", code, &out, &stderr)
	}
	var report preview
	if err := json.Unmarshal(out.Bytes(), &report); err != nil || report.Source != "opencode" || len(report.SourceWarnings) == 0 || report.TargetInspection == nil || report.TargetInspection.ReadyForApply || len(report.TargetInspection.Intents.Operations) != 1 {
		t.Fatalf("report %+v: %v", report, err)
	}
	if !reflect.DeepEqual(snapshot(t, base), before) {
		t.Fatal("preview modified fixture")
	}
}
