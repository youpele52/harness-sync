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

func TestInlineSubstitutionIsNotReadOrRendered(t *testing.T) {
	base := t.TempDir()
	source, stateDir := filepath.Join(base, "source"), filepath.Join(base, "state")
	for _, dir := range []string{filepath.Join(source, "skills"), filepath.Join(source, "agents")} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	secret := "fixture-private-content"
	if err := os.WriteFile(filepath.Join(source, "private.txt"), []byte(secret), 0600); err != nil {
		t.Fatal(err)
	}
	config := `{"agents":{"review":{"description":"Review","system":"{file:private.txt}"}}}`
	if err := os.WriteFile(filepath.Join(source, "opencode.json"), []byte(config), 0600); err != nil {
		t.Fatal(err)
	}
	before := snapshot(t, base)
	var out, stderr bytes.Buffer
	args := []string{"--dry-run", "--source-root", source, "--state-dir", stateDir, "--render-target", "cursor", "--report"}
	if code := Run(args, &out, &stderr); code != 0 || !strings.Contains(out.String(), "unresolved file or environment substitution") || strings.Contains(out.String(), secret) {
		t.Fatalf("exit %d: %s %s", code, &out, &stderr)
	}
	var report preview
	if err := json.Unmarshal(out.Bytes(), &report); err != nil || report.Canonical == nil || len(report.Canonical.Skipped) != 1 || len(report.RenderedAgents) != 0 {
		t.Fatalf("report %+v: %v", report, err)
	}
	if !reflect.DeepEqual(snapshot(t, base), before) {
		t.Fatal("inspection changed fixture")
	}
}
