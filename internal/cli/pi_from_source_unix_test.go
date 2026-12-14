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

	"harness-sync/internal/plan"
)

func TestCodexSplitSkillRootPiFilteredPreview(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	config, piRoot, stateDir := filepath.Join(home, "codex"), filepath.Join(home, "pi"), filepath.Join(home, "state")
	skillRoot := filepath.Join(home, ".agents", "skills")
	for _, dir := range []string{filepath.Join(config, "agents"), filepath.Join(skillRoot, "portable"), filepath.Join(skillRoot, "browser"), piRoot} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	for name, body := range map[string]string{"portable": "Body", "browser": "browser_click"} {
		content := "---\nname: " + name + "\ndescription: Example\n---\n" + body + "\n"
		if err := os.WriteFile(filepath.Join(skillRoot, name, "SKILL.md"), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	before := snapshot(t, home)
	args := []string{"--dry-run", "--source", "codex", "--source-root", config, "--state-dir", stateDir, "--inspect-target", "pi", "--target-root", piRoot, "--report"}
	var out, stderr bytes.Buffer
	if code := Run(args, &out, &stderr); code != 3 {
		t.Fatalf("exit %d: %s %s", code, &out, &stderr)
	}
	var report preview
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	view := report.TargetInspection
	if view == nil || !view.Intents.Blocked || view.PiFilteredView == nil || view.PiFilteredView.Source != skillRoot || len(view.PiFilteredView.Intents.Operations) != 1 || view.PiFilteredView.Intents.Operations[0].Value != filepath.Join(skillRoot, "portable") || !strings.Contains(out.String(), "documented shared skill discovery") {
		t.Fatalf("split roots %+v", view)
	}
	if !reflect.DeepEqual(snapshot(t, home), before) {
		t.Fatal("inspection changed fixture")
	}
}

func TestPiFiltersUninspectedSourceSkillsEvenWithoutExplicitExclusions(t *testing.T) {
	base := t.TempDir()
	source, piRoot, stateDir := filepath.Join(base, "claude"), filepath.Join(base, "pi"), filepath.Join(base, "state")
	for _, dir := range []string{filepath.Join(source, "skills", "portable"), filepath.Join(source, "skills", "unknown"), filepath.Join(source, "agents"), piRoot} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(source, "skills", "portable", "SKILL.md"), []byte("---\nname: portable\ndescription: Portable\n---\nBody\n"), 0600); err != nil {
		t.Fatal(err)
	}
	before := snapshot(t, base)
	args := []string{"--dry-run", "--source", "claude-code", "--source-root", source, "--state-dir", stateDir, "--inspect-target", "pi", "--target-root", piRoot, "--report"}
	var out, stderr bytes.Buffer
	if code := Run(args, &out, &stderr); code != 0 {
		t.Fatalf("exit %d: %s %s", code, &out, &stderr)
	}
	var report preview
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	inspection := report.TargetInspection
	if report.Portability == nil || len(report.Portability.Excluded) != 0 || inspection == nil || inspection.PiFilteredView == nil || inspection.PiFilteredView.Reason != "uninspected source skill entries" || inspection.PiSettings == nil || inspection.PiSettings.After != plan.PiFilteredViewPath(stateDir, piRoot) || len(inspection.Skipped) != 1 {
		t.Fatalf("uninspected source %+v", report)
	}
	if !reflect.DeepEqual(snapshot(t, base), before) {
		t.Fatal("inspection changed fixture")
	}
}

func TestClaudeSourcePiFilteredPreviewSkipsUnverifiedAgents(t *testing.T) {
	base := t.TempDir()
	source, piRoot, stateDir := filepath.Join(base, "claude"), filepath.Join(base, "pi"), filepath.Join(base, "state")
	for _, dir := range []string{filepath.Join(source, "skills", "portable"), filepath.Join(source, "skills", "browser"), filepath.Join(source, "agents"), piRoot} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	for file, content := range map[string]string{
		filepath.Join(source, "skills", "portable", "SKILL.md"): "---\nname: portable\ndescription: Portable\n---\nBody\n",
		filepath.Join(source, "skills", "browser", "SKILL.md"):  "---\nname: browser\ndescription: Browser\n---\nbrowser_click\n",
		filepath.Join(source, "agents", "review.md"):            "---\nname: review\ndescription: Review\nmodel: custom\n---\nBody\n",
	} {
		if err := os.WriteFile(file, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	before := snapshot(t, base)
	args := []string{"--dry-run", "--source", "claude-code", "--source-root", source, "--state-dir", stateDir, "--inspect-target", "pi", "--target-root", piRoot, "--report"}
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
		if inspection == nil || inspection.ReadyForApply || inspection.PiFilteredView == nil || inspection.PiFilteredView.Path != plan.PiFilteredViewPath(stateDir, piRoot) || len(inspection.PiFilteredView.Intents.Operations) != 1 || inspection.PiAgents == nil {
			t.Fatalf("inspection %+v", inspection)
		}
		if !prepare && inspection.PiAgents.Status != "skipped" {
			t.Fatalf("agent default %+v", inspection.PiAgents)
		}
		if prepare && (inspection.PiAgents.Status != "prepare_unverified" || len(report.RenderedAgents) != 1 || !strings.Contains(strings.Join(report.RenderedAgents[0].Warnings, " "), "model")) {
			t.Fatalf("agent preparation %+v", report)
		}
	}
	var out, stderr bytes.Buffer
	if code := Run(append(args, "--prune"), &out, &stderr); code != 3 || !strings.Contains(out.String(), "source promotion is unverified") {
		t.Fatalf("prune exit %d: %s %s", code, &out, &stderr)
	}
	if !reflect.DeepEqual(snapshot(t, base), before) {
		t.Fatal("inspection changed fixture")
	}
}
