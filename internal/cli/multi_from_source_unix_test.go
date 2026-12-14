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

func TestClaudeSourceCombinedOpenCodeAndPiPreview(t *testing.T) {
	base := t.TempDir()
	source, opencodeRoot, piRoot, stateDir := filepath.Join(base, "claude"), filepath.Join(base, "opencode"), filepath.Join(base, "pi"), filepath.Join(base, "state")
	for _, dir := range []string{filepath.Join(source, "skills", "portable"), filepath.Join(source, "skills", "browser"), filepath.Join(source, "agents"), opencodeRoot, piRoot} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	for name, content := range map[string]string{
		filepath.Join(source, "skills", "portable", "SKILL.md"): "---\nname: portable\ndescription: Portable\n---\nBody\n",
		filepath.Join(source, "skills", "browser", "SKILL.md"):  "---\nname: browser\ndescription: Browser\n---\nbrowser_click\n",
		filepath.Join(source, "agents", "review.md"):            "---\nname: review\ndescription: Review\n---\nBody\n",
	} {
		if err := os.WriteFile(name, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	before := snapshot(t, base)
	args := []string{"--dry-run", "--source", "claude-code", "--source-root", source, "--state-dir", stateDir, "--inspect-target", "opencode", "--inspect-target", "pi", "--target-root-for", "opencode=" + opencodeRoot, "--target-root-for", "pi=" + piRoot, "--report"}
	var out, stderr bytes.Buffer
	if code := Run(args, &out, &stderr); code != 0 {
		t.Fatalf("exit %d: %s %s", code, &out, &stderr)
	}
	var report preview
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	inspection := report.TargetInspection
	if inspection == nil || inspection.ReadyForApply || inspection.Target != "multiple" || inspection.PiFilteredView == nil || inspection.PiAgents == nil || inspection.PiAgents.Status != "skipped" || len(inspection.Intents.Operations) != 3 || len(inspection.Intents.Stale) != 0 {
		t.Fatalf("report %+v", report)
	}
	out.Reset()
	stderr.Reset()
	if code := Run(append(args, "--prune"), &out, &stderr); code != 3 || !strings.Contains(out.String(), "source promotion is unverified") {
		t.Fatalf("prune exit %d: %s %s", code, &out, &stderr)
	}
	if !reflect.DeepEqual(snapshot(t, base), before) {
		t.Fatal("combined inspection changed fixture")
	}
}
