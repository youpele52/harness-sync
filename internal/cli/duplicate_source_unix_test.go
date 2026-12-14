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

func TestAmbiguousSourceConfigBlocksAllTargetInspection(t *testing.T) {
	base := t.TempDir()
	source, target, stateDir := filepath.Join(base, "source"), filepath.Join(base, "target"), filepath.Join(base, "state")
	for _, dir := range []string{filepath.Join(source, "skills"), filepath.Join(source, "agents"), target} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	config := `{"agent":{"hidden":{"description":"hidden"}},"agent":{}}`
	if err := os.WriteFile(filepath.Join(source, "opencode.json"), []byte(config), 0600); err != nil {
		t.Fatal(err)
	}
	before := snapshot(t, base)
	var out, stderr bytes.Buffer
	args := []string{"--dry-run", "--source-root", source, "--state-dir", stateDir, "--inspect-target", "claude-code", "--target-root", target, "--report"}
	if code := Run(args, &out, &stderr); code != 3 {
		t.Fatalf("exit %d: %s %s", code, &out, &stderr)
	}
	var report preview
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if report.TargetInspection != nil || report.ExitCode != 3 || len(report.Errors) != 1 || !strings.Contains(report.Errors[0], "duplicate") {
		t.Fatalf("report %+v", report)
	}
	if !reflect.DeepEqual(snapshot(t, base), before) {
		t.Fatal("ambiguous source inspection changed fixture")
	}
}
