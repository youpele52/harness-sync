//go:build darwin || linux

package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"harness-sync/internal/plan"
)

func TestForeignPiViewBlocksEveryCombinedTarget(t *testing.T) {
	base := t.TempDir()
	source, stateDir, piRoot, cursor := filepath.Join(base, "source"), filepath.Join(base, "state"), filepath.Join(base, "pi"), filepath.Join(base, "cursor")
	for _, dir := range []string{filepath.Join(source, "skills", "portable"), filepath.Join(source, "skills", "browser"), filepath.Join(source, "agents"), plan.PiFilteredViewPath(stateDir, piRoot), piRoot, cursor} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	for file, content := range map[string]string{
		filepath.Join(source, "opencode.json"):                              `{}`,
		filepath.Join(source, "skills", "portable", "SKILL.md"):             "---\ndescription: Portable\n---\nBody\n",
		filepath.Join(source, "skills", "browser", "SKILL.md"):              "---\ndescription: Browser\n---\nbrowser_click\n",
		filepath.Join(plan.PiFilteredViewPath(stateDir, piRoot), "foreign"): "user content",
	} {
		if err := os.WriteFile(file, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	before := snapshot(t, base)
	args := []string{"--dry-run", "--source-root", source, "--state-dir", stateDir, "--inspect-target", "pi", "--inspect-target", "cursor", "--target-root-for", "pi=" + piRoot, "--target-root-for", "cursor=" + cursor, "--report"}
	var out, stderr bytes.Buffer
	if code := Run(args, &out, &stderr); code != 3 {
		t.Fatalf("exit %d: %s %s", code, &out, &stderr)
	}
	var report preview
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	inspection := report.TargetInspection
	if inspection == nil || !inspection.Intents.Blocked || inspection.ReadyForApply || inspection.PiFilteredView == nil || len(inspection.PiFilteredView.Intents.Conflicts) == 0 {
		t.Fatalf("report %+v", report)
	}
	if operations, err := inspection.Intents.ReadyOperations(); err == nil || len(operations) != 0 {
		t.Fatal("foreign view allowed combined operations")
	}
	if !reflect.DeepEqual(snapshot(t, base), before) {
		t.Fatal("combined preview changed fixture")
	}
}
