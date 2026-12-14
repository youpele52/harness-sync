package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestRestrictedStatusDoesNotClaimOverallHealth(t *testing.T) {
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
	before := snapshot(t, base)
	var out, stderr bytes.Buffer
	args := []string{"--status", "--source-root", source, "--state-dir", stateDir, "--inspect-target", "claude-code", "--target-root", target, "--report"}
	if code := Run(args, &out, &stderr); code != 0 {
		t.Fatalf("exit %d: %s %s", code, &out, &stderr)
	}
	var result preview
	if err := json.Unmarshal(out.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.Mode != "status" || result.Status != "incomplete" || result.TargetInspection == nil || result.TargetInspection.ReadyForApply || len(result.TargetInspection.Intents.Operations) != 0 {
		t.Fatalf("report %+v", result)
	}
	if after := snapshot(t, base); !reflect.DeepEqual(before, after) {
		t.Fatalf("status modified fixture: %v", after)
	}
}
