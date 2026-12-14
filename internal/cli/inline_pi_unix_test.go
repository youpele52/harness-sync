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

func TestInlineAgentPiPreparationIsExplicitAndReadOnly(t *testing.T) {
	base := t.TempDir()
	t.Setenv("HOME", base)
	t.Setenv("USERPROFILE", base)
	source, piRoot, stateDir := filepath.Join(base, "source"), filepath.Join(base, "pi"), filepath.Join(base, "state")
	for _, dir := range []string{filepath.Join(source, "skills"), filepath.Join(source, "agents"), piRoot} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	config := `{"agents":{"review":{"description":"Review","system":"Inspect carefully."}}}`
	if err := os.WriteFile(filepath.Join(source, "opencode.json"), []byte(config), 0600); err != nil {
		t.Fatal(err)
	}
	before := snapshot(t, base)
	args := []string{"--dry-run", "--source-root", source, "--state-dir", stateDir, "--inspect-target", "pi", "--target-root", piRoot, "--report"}
	for _, prepare := range []bool{false, true} {
		invocation := append([]string{}, args...)
		if prepare {
			invocation = append(invocation, "--prepare-pi-agents")
		}
		var out, stderr bytes.Buffer
		if code := Run(invocation, &out, &stderr); code != 0 {
			t.Fatalf("exit %d: %s %s", code, &out, &stderr)
		}
		var report preview
		if err := json.Unmarshal(out.Bytes(), &report); err != nil {
			t.Fatal(err)
		}
		if report.TargetInspection == nil || report.TargetInspection.ReadyForApply || report.TargetInspection.PiAgents == nil {
			t.Fatalf("report %+v", report)
		}
		if !prepare && (report.TargetInspection.PiAgents.Status != "skipped" || len(report.TargetInspection.Intents.Operations) != 0) {
			t.Fatalf("default %+v", report)
		}
		if prepare && (report.TargetInspection.PiAgents.Status != "prepare_unverified" || len(report.TargetInspection.Intents.Operations) != 1 || len(report.RenderedAgents) != 1 || !strings.Contains(strings.Join(report.RenderedAgents[0].Warnings, " "), "V2-shaped candidate")) {
			t.Fatalf("prepared %+v", report)
		}
	}
	if !reflect.DeepEqual(snapshot(t, base), before) {
		t.Fatal("preview changed fixture")
	}
}
