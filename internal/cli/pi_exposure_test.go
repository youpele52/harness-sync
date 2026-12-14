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

func TestPiAllExcludedSkillsDoNotCreateEmptyViewCandidates(t *testing.T) {
	base := t.TempDir()
	t.Setenv("HOME", base)
	t.Setenv("USERPROFILE", base)
	source, piRoot, stateDir := filepath.Join(base, "source"), filepath.Join(base, "pi"), filepath.Join(base, "state")
	for _, dir := range []string{filepath.Join(source, "skills", "browser"), filepath.Join(source, "agents"), piRoot} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(source, "opencode.json"), []byte(`{}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "skills", "browser", "SKILL.md"), []byte("---\ndescription: Browser\n---\nbrowser_click\n"), 0600); err != nil {
		t.Fatal(err)
	}
	before := snapshot(t, base)
	args := []string{"--dry-run", "--source-root", source, "--state-dir", stateDir, "--inspect-target", "pi", "--target-root", piRoot, "--report"}
	var out, stderr bytes.Buffer
	if code := Run(args, &out, &stderr); code != 0 {
		t.Fatalf("exit %d: %s %s", code, &out, &stderr)
	}
	var report preview
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	inspection := report.TargetInspection
	if inspection == nil || inspection.PiFilteredView == nil || inspection.PiSettings == nil || inspection.PiSettings.Action != "not_needed" || len(inspection.Directories) != 0 || len(inspection.Intents.Operations) != 0 {
		t.Fatalf("report %+v", report)
	}
	if !reflect.DeepEqual(snapshot(t, base), before) {
		t.Fatal("preview changed fixture")
	}
}

func TestPiIllustrationUsesFilteredViewForExcludedSkills(t *testing.T) {
	base := t.TempDir()
	source, piRoot := filepath.Join(base, "source"), filepath.Join(base, "pi")
	for _, dir := range []string{filepath.Join(source, "skills", "portable"), filepath.Join(source, "skills", "browser"), filepath.Join(source, "agents"), piRoot} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	for name, content := range map[string]string{
		filepath.Join(source, "opencode.json"):                  `{}`,
		filepath.Join(source, "skills", "portable", "SKILL.md"): "---\ndescription: Portable\n---\nBody\n",
		filepath.Join(source, "skills", "browser", "SKILL.md"):  "---\ndescription: Browser only\n---\nbrowser_click\n",
	} {
		if err := os.WriteFile(name, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	before := snapshot(t, base)
	var out, stderr bytes.Buffer
	args := []string{"--dry-run", "--source-root", source, "--state-dir", filepath.Join(base, "state"), "--preview-pi", "--pi-root", piRoot, "--report"}
	if code := Run(args, &out, &stderr); code != 0 {
		t.Fatalf("exit %d: %s %s", code, &out, &stderr)
	}
	var report preview
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	view := plan.PiFilteredViewPath(filepath.Join(base, "state"), piRoot)
	if report.PiPreview == nil || report.PiPreview.ExposureStatus != "filtered-view-candidate-not-verified" || report.PiPreview.Settings.Action != "insert" || report.PiPreview.Settings.After != view || len(report.PiPreview.ExcludedSkills) != 1 || !strings.Contains(report.PiPreview.Settings.Reason, "filtered view") {
		t.Fatalf("report %+v", report)
	}
	out.Reset()
	stderr.Reset()
	inspectionArgs := []string{"--dry-run", "--source-root", source, "--state-dir", filepath.Join(base, "state"), "--inspect-target", "pi", "--target-root", piRoot, "--report"}
	if code := Run(inspectionArgs, &out, &stderr); code != 0 {
		t.Fatalf("target exit %d: %s %s", code, &out, &stderr)
	}
	report = preview{}
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	inspection := report.TargetInspection
	if inspection == nil || inspection.ReadyForApply || inspection.PiFilteredView == nil || inspection.PiSettings == nil || inspection.PiFilteredView.Path != view || len(inspection.PiFilteredView.Intents.Operations) != 1 || inspection.PiFilteredView.Intents.Operations[0].Destination != filepath.Join(view, "portable") || inspection.PiSettings.After != view {
		t.Fatalf("inspection %+v", inspection)
	}
	if after := snapshot(t, base); !reflect.DeepEqual(before, after) {
		t.Fatalf("fixture modified: %v", after)
	}
	for _, path := range []string{filepath.Join(source, "skills"), filepath.Join(source, "skills", "browser"), source} {
		settings, err := json.Marshal(map[string]any{"skills": []string{path}})
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(piRoot, "settings.json"), settings, 0600); err != nil {
			t.Fatal(err)
		}
		before = snapshot(t, base)
		out.Reset()
		stderr.Reset()
		if code := Run(inspectionArgs, &out, &stderr); code != 3 || !strings.Contains(out.String(), "overlaps the source directory containing unverified or excluded skills") {
			t.Fatalf("existing path %s: exit %d: %s %s", path, code, &out, &stderr)
		}
		if after := snapshot(t, base); !reflect.DeepEqual(before, after) {
			t.Fatalf("conflict changed fixture: %v", after)
		}
	}
}
