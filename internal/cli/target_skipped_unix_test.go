//go:build darwin || linux

package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSkippedSourceAgentBlocksOpenCodeStaleClassification(t *testing.T) {
	base := t.TempDir()
	source, target, stateDir := filepath.Join(base, "claude"), filepath.Join(base, "opencode"), filepath.Join(base, "state")
	for _, dir := range []string{filepath.Join(source, "agents"), filepath.Join(target, "agents"), stateDir} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(source, "agents", "unknown.md"), []byte("---\nname: unknown\n---\nNo description\n"), 0600); err != nil {
		t.Fatal(err)
	}
	var out, stderr bytes.Buffer
	args := []string{"--dry-run", "--source", "claude-code", "--source-root", source, "--state-dir", stateDir, "--inspect-target", "opencode", "--target-root", target, "--report"}
	if code := Run(args, &out, &stderr); code != 0 {
		t.Fatalf("exit %d: %s %s", code, &out, &stderr)
	}
	var report preview
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if report.TargetInspection == nil || report.TargetInspection.ReadyForApply || len(report.TargetInspection.Skipped) != 1 || report.TargetInspection.Skipped[0].Artifact != "source-agent" || len(report.TargetInspection.Intents.Stale) != 0 {
		t.Fatalf("report %+v", report)
	}
	out.Reset()
	stderr.Reset()
	if code := Run(append(args, "--prune"), &out, &stderr); code != 3 || !strings.Contains(out.String(), "source promotion is not established") {
		t.Fatalf("prune exit %d: %s %s", code, &out, &stderr)
	}
}
