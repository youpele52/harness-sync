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

func TestRestrictedNativeTargetInspectionsAreNotAuthorizations(t *testing.T) {
	for _, tc := range []struct{ harness, agentName string }{
		{"cursor", "review.md"}, {"gemini", "review.md"}, {"copilot", "review.agent.md"}, {"devin-local", "review.md"}, {"omp", "review.md"},
	} {
		t.Run(tc.harness, func(t *testing.T) {
			base := t.TempDir()
			source, target, stateDir := filepath.Join(base, "source"), filepath.Join(base, "target"), filepath.Join(base, "state")
			for _, dir := range []string{filepath.Join(source, "skills", "example"), filepath.Join(source, "agents"), filepath.Join(target, "skills"), filepath.Join(target, "agents"), stateDir} {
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
			var out, stderr bytes.Buffer
			args := []string{"--dry-run", "--source-root", source, "--state-dir", stateDir, "--inspect-target", tc.harness, "--target-root", target, "--report"}
			if code := Run(args, &out, &stderr); code != 0 {
				t.Fatalf("exit %d: %s %s", code, &out, &stderr)
			}
			var report preview
			if err := json.Unmarshal(out.Bytes(), &report); err != nil {
				t.Fatal(err)
			}
			if report.TargetInspection == nil || report.TargetInspection.Target != tc.harness || report.TargetInspection.ReadyForApply || len(report.TargetInspection.Intents.Operations) != 2 {
				t.Fatalf("report %+v", report)
			}
			found := false
			for _, op := range report.TargetInspection.Intents.Operations {
				if op.Destination == filepath.Join(target, "agents", tc.agentName) {
					found = true
				}
			}
			if !found {
				t.Fatalf("missing agent candidate: %+v", report.TargetInspection.Intents)
			}
			if tc.harness == "cursor" && !strings.Contains(report.TargetInspection.Capabilities[1].Scope, "CLI home agents are unsupported") {
				t.Fatal("missing Cursor CLI caveat")
			}
			if after := snapshot(t, base); !reflect.DeepEqual(before, after) {
				t.Fatalf("fixture changed: %v", after)
			}
		})
	}
}
