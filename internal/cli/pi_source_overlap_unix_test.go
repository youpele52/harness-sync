//go:build darwin || linux

package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestPiSourceRejectsCodexSharedSkillDestination(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	source, config, stateDir := filepath.Join(home, "pi"), filepath.Join(home, "codex"), filepath.Join(home, "state")
	shared := filepath.Join(home, ".agents", "skills")
	for _, dir := range []string{filepath.Join(source, "skills", "portable"), filepath.Join(source, "agents"), filepath.Join(config, "agents"), shared} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(source, "skills", "portable", "SKILL.md"), []byte("---\nname: portable\ndescription: Portable\n---\nBody\n"), 0600); err != nil {
		t.Fatal(err)
	}
	before := snapshot(t, home)
	args := []string{"--dry-run", "--source", "pi", "--source-root", source, "--state-dir", stateDir, "--inspect-target", "codex", "--target-root", config, "--report"}
	var out, stderr bytes.Buffer
	if code := Run(args, &out, &stderr); code != 3 || !strings.Contains(out.String(), "overlapping paths") {
		t.Fatalf("exit %d: %s %s", code, &out, &stderr)
	}
	if !reflect.DeepEqual(snapshot(t, home), before) {
		t.Fatal("overlap inspection changed fixture")
	}
}
