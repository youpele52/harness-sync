//go:build darwin || linux

package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestRestrictedPiInspectionDefaultsToSkipAndDoesNotInstall(t *testing.T) {
	base := t.TempDir()
	source, target, stateDir := filepath.Join(base, "source"), filepath.Join(base, "pi"), filepath.Join(base, "missing-state")
	for _, dir := range []string{filepath.Join(source, "skills", "example"), filepath.Join(source, "agents"), target} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	for name, content := range map[string]string{
		filepath.Join(source, "opencode.json"):                 `{}`,
		filepath.Join(source, "skills", "example", "SKILL.md"): "---\ndescription: Example\n---\nBody\n",
		filepath.Join(source, "agents", "review.md"):           "---\ndescription: Review\n---\nBody\n",
		filepath.Join(target, "settings.json"):                 fmt.Sprintf(`{"packages":[],"skills":[%q],"theme":"dark"}`, filepath.Join(base, "user-added")),
	} {
		if err := os.WriteFile(name, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	before := snapshot(t, base)
	args := []string{"--dry-run", "--source-root", source, "--state-dir", stateDir, "--inspect-target", "pi", "--target-root", target, "--report"}
	for _, prepare := range []bool{false, true} {
		var out, stderr bytes.Buffer
		invocation := append([]string{}, args...)
		if prepare {
			invocation = append(invocation, "--prepare-pi-agents")
		}
		if code := Run(invocation, &out, &stderr); code != 0 {
			t.Fatalf("exit %d: %s %s", code, &out, &stderr)
		}
		var report preview
		if err := json.Unmarshal(out.Bytes(), &report); err != nil {
			t.Fatal(err)
		}
		p := report.TargetInspection
		if p == nil || p.ReadyForApply || p.PiSettings == nil || p.PiSettings.Action != "insert" || p.PiAgents == nil || !strings.Contains(p.PiAgents.Reason, "extension not verified") || len(p.PortableSkills) != 1 {
			t.Fatalf("report %+v", report)
		}
		if !prepare && (p.PiAgents.Status != "skipped" || len(p.Intents.Operations) != 0 || len(p.Skipped) != 1) {
			t.Fatalf("default %+v", p)
		}
		if prepare && (p.PiAgents.Status != "prepare_unverified" || len(p.Intents.Operations) != 1 || len(p.Directories) != 1) {
			t.Fatalf("prepared %+v", p)
		}
	}
	statusArgs := append([]string{}, args...)
	statusArgs[0] = "--status"
	var statusOut, statusErr bytes.Buffer
	if code := Run(statusArgs, &statusOut, &statusErr); code != 3 {
		t.Fatalf("status exit %d: %s %s", code, &statusOut, &statusErr)
	}
	var statusReport preview
	if err := json.Unmarshal(statusOut.Bytes(), &statusReport); err != nil || statusReport.Status != "drift" {
		t.Fatalf("status %+v: %v", statusReport, err)
	}
	if after := snapshot(t, base); !reflect.DeepEqual(before, after) {
		t.Fatalf("inspection changed fixture: %v", after)
	}
}
