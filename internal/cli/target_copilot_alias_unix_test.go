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

func TestCopilotAlternateAgentFormBlocksCandidateWrites(t *testing.T) {
	base := t.TempDir()
	source, target, stateDir := filepath.Join(base, "source"), filepath.Join(base, "target"), filepath.Join(base, "state")
	for _, dir := range []string{filepath.Join(source, "skills"), filepath.Join(source, "agents"), filepath.Join(target, "skills"), filepath.Join(target, "agents"), stateDir} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(source, "opencode.json"), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "agents", "review.md"), []byte("---\ndescription: Review\n---\nBody\n"), 0600); err != nil {
		t.Fatal(err)
	}
	foreign := filepath.Join(target, "agents", "review.md")
	if err := os.WriteFile(foreign, []byte("user profile"), 0600); err != nil {
		t.Fatal(err)
	}
	var out, stderr bytes.Buffer
	args := []string{"--dry-run", "--source-root", source, "--state-dir", stateDir, "--inspect-target", "copilot", "--target-root", target, "--report"}
	if code := Run(args, &out, &stderr); code != 3 {
		t.Fatalf("exit %d: %s %s", code, &out, &stderr)
	}
	var report preview
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if report.TargetInspection == nil || !report.TargetInspection.Intents.Blocked || len(report.TargetInspection.Intents.Conflicts) != 1 || !strings.Contains(report.TargetInspection.Intents.Conflicts[0].Reason, "alternate Copilot") {
		t.Fatalf("report %+v", report)
	}
	data, err := os.ReadFile(foreign)
	if err != nil || string(data) != "user profile" {
		t.Fatalf("foreign profile changed: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(target, "agents", "review.agent.md")); !os.IsNotExist(err) {
		t.Fatalf("candidate created: %v", err)
	}
}
