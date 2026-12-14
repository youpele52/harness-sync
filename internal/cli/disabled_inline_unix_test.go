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

func TestDisabledInlineAgentIsReportedAndPruneIsBlocked(t *testing.T) {
	base := t.TempDir()
	source, target, stateDir := filepath.Join(base, "source"), filepath.Join(base, "target"), filepath.Join(base, "state")
	for _, dir := range []string{filepath.Join(source, "skills", "portable"), filepath.Join(source, "agents"), target} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(source, "opencode.json"), []byte(`{"agents":{"review":{"disabled":true}}}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "skills", "portable", "SKILL.md"), []byte("---\ndescription: Portable\n---\nBody\n"), 0600); err != nil {
		t.Fatal(err)
	}
	before := snapshot(t, base)
	args := []string{"--dry-run", "--source-root", source, "--state-dir", stateDir, "--inspect-target", "cursor", "--target-root", target, "--report"}
	var out, stderr bytes.Buffer
	if code := Run(args, &out, &stderr); code != 0 {
		t.Fatalf("exit %d: %s %s", code, &out, &stderr)
	}
	var report preview
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if report.Canonical == nil || len(report.Canonical.Skipped) != 1 || report.TargetInspection == nil || len(report.TargetInspection.Skipped) != 1 || len(report.TargetInspection.Intents.Operations) != 1 || report.TargetInspection.Intents.Operations[0].Kind != "link" {
		t.Fatalf("report %+v", report)
	}
	out.Reset()
	stderr.Reset()
	if code := Run(append(args, "--prune"), &out, &stderr); code != 3 || !strings.Contains(out.String(), "source definitions are skipped") {
		t.Fatalf("prune exit %d: %s %s", code, &out, &stderr)
	}
	if !reflect.DeepEqual(snapshot(t, base), before) {
		t.Fatal("inspection changed fixture")
	}
}
