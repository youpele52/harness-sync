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

func TestMultiTargetPiSkipAndConflictAreGlobal(t *testing.T) {
	base := t.TempDir()
	source, cursor, piRoot, stateDir := filepath.Join(base, "source"), filepath.Join(base, "cursor"), filepath.Join(base, "pi"), filepath.Join(base, "state")
	for _, dir := range []string{filepath.Join(source, "skills", "example"), filepath.Join(source, "agents"), cursor, piRoot} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	for name, content := range map[string]string{
		filepath.Join(source, "opencode.json"):                 `{}`,
		filepath.Join(source, "skills", "example", "SKILL.md"): "---\ndescription: Example\n---\nBody\n",
		filepath.Join(source, "agents", "review.md"):           "---\ndescription: Review\n---\nBody\n",
		filepath.Join(piRoot, "settings.json"):                 `{"packages":[]}`,
	} {
		if err := os.WriteFile(name, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	before := snapshot(t, base)
	args := []string{"--dry-run", "--source-root", source, "--state-dir", stateDir, "--inspect-target", "pi", "--inspect-target", "cursor", "--target-root-for", "pi=" + piRoot, "--target-root-for", "cursor=" + cursor, "--report"}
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
		inspection := report.TargetInspection
		if inspection == nil || inspection.ReadyForApply || inspection.PiSettings == nil || inspection.PiSettings.Action != "insert" || inspection.PiAgents == nil {
			t.Fatalf("report %+v", report)
		}
		if !prepare && (inspection.PiAgents.Status != "skipped" || len(inspection.Intents.Operations) != 2) {
			t.Fatalf("default %+v", inspection)
		}
		if prepare && (inspection.PiAgents.Status != "prepare_unverified" || len(inspection.Intents.Operations) != 3) {
			t.Fatalf("prepared %+v", inspection)
		}
	}
	if !reflect.DeepEqual(snapshot(t, base), before) {
		t.Fatal("inspection changed fixture")
	}
	if err := os.WriteFile(filepath.Join(piRoot, "settings.json"), []byte(`{"skills":["relative-entry"]}`), 0600); err != nil {
		t.Fatal(err)
	}
	before = snapshot(t, base)
	var out, stderr bytes.Buffer
	if code := Run(args, &out, &stderr); code != 3 {
		t.Fatalf("conflict exit %d: %s %s", code, &out, &stderr)
	}
	var report preview
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if report.TargetInspection == nil || !report.TargetInspection.Intents.Blocked || report.TargetInspection.PiSettings.Action != "conflict" {
		t.Fatalf("conflict %+v", report)
	}
	if operations, err := report.TargetInspection.Intents.ReadyOperations(); err == nil || len(operations) != 0 {
		t.Fatal("Pi conflict did not block other targets")
	}
	if !reflect.DeepEqual(snapshot(t, base), before) {
		t.Fatal("conflicted inspection changed fixture")
	}
	excludedDir := filepath.Join(source, "skills", "browser")
	if err := os.Mkdir(excludedDir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(excludedDir, "SKILL.md"), []byte("---\ndescription: Browser\n---\nbrowser_click\n"), 0600); err != nil {
		t.Fatal(err)
	}
	before = snapshot(t, base)
	out.Reset()
	stderr.Reset()
	if code := Run(args, &out, &stderr); code != 3 {
		t.Fatalf("excluded exit %d: %s %s", code, &out, &stderr)
	}
	if !bytes.Contains(out.Bytes(), []byte("unverified or excluded skill exposure cannot be ruled out")) {
		t.Fatalf("missing existing-settings conflict: %s", &out)
	}
	report = preview{}
	if err := json.Unmarshal(out.Bytes(), &report); err != nil || report.TargetInspection == nil || report.TargetInspection.PiFilteredView == nil {
		t.Fatalf("filtered view missing: %+v %v", report, err)
	}
	if !reflect.DeepEqual(snapshot(t, base), before) {
		t.Fatal("excluded inspection changed fixture")
	}
}
