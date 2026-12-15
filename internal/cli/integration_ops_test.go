package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestSyncOperatingSkillExcluded(t *testing.T) {
	home := syntheticHome(t)
	var out, stderr bytes.Buffer
	if code := Main([]string{"skill", "install", "--target", "opencode", "--yes"}, &out, &stderr); code != 0 {
		t.Fatal(code, stderr.String())
	}
	path := filepath.Join(home, ".config/opencode/skills/harness-sync/SKILL.md")
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
	before := snapshot(t, home)
	d := readDiagnostic(t, 0, "diff", "--source", "opencode", "--target", "claude-code")
	if len(d.Operations) != 2 || d.Skills != 1 {
		t.Fatal(d)
	}
	if !reflect.DeepEqual(before, snapshot(t, home)) {
		t.Fatal("diff changed registered files")
	}
	if err := os.WriteFile(path, []byte("local edits"), 0600); err != nil {
		t.Fatal(err)
	}
	d = readDiagnostic(t, 0, "validate", "--source", "opencode")
	if d.Skills != 1 {
		t.Fatal(d)
	}
	if code := Main([]string{"skill", "update", "--yes"}, &out, &stderr); code != 0 && !strings.Contains(out.String(), "modified") {
		t.Fatal(code, stderr.String())
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "local edits" {
		t.Fatal(err, string(data))
	}
}

func TestSyncDiffForeignConflictStaysVisible(t *testing.T) {
	home := syntheticHome(t)
	folder := filepath.Join(home, ".claude/agents")
	if err := os.MkdirAll(folder, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "review.md"), []byte("private text"), 0600); err != nil {
		t.Fatal(err)
	}
	before := snapshot(t, home)
	d := readDiagnostic(t, 3, "diff", "--source", "opencode", "--target", "claude-code", "--skill", "example")
	if len(d.Conflicts) != 1 || len(d.Operations) != 1 || !reflect.DeepEqual(before, snapshot(t, home)) {
		t.Fatal(d)
	}
}

func TestSyncHelpForNewCommands(t *testing.T) {
	t.Setenv("COLUMNS", "44")
	for _, name := range []string{"doctor", "validate", "diff", "watch", "rollback", "skill"} {
		var out, stderr bytes.Buffer
		if code := Main([]string{name, "--help"}, &out, &stderr); code != 0 || stderr.Len() != 0 || !strings.Contains(out.String(), "hs "+name) {
			t.Fatal(name, code, out.String(), stderr.String())
		}
		checkWidth(t, out.String(), 44)
	}
}
