package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestRollbackRangeVerified(t *testing.T) {
	base := syntheticHome(t)
	args := []string{"--source", "opencode", "--target", "claude-code", "--copy-skills"}
	first := runSync(t, 0, args...)
	id := filepath.Base(first.Backup)
	path := filepath.Join(base, ".claude/agents/review.md")
	orig, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"Second", "Third"} {
		if err := os.WriteFile(filepath.Join(base, ".config/opencode/agents/review.md"), []byte("---\ndescription: Review\nmode: subagent\n---\n"+text+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
		runSync(t, 0, args...)
	}
	before := snapshot(t, base)
	a := answers{t: t}
	out := a.run(0, "rollback", "--to", id, "--dry-run")
	if !strings.Contains(out, "review.md") || !reflect.DeepEqual(before, snapshot(t, base)) {
		t.Fatal(out)
	}
	a.run(130, "rollback", "--to", id)
	a.run(0, "rollback", "--to", id, "--yes")
	actual, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(orig, actual) {
		t.Fatal(err, string(actual))
	}
	r := runSync(t, 0, append(args, "--dry-run")...)
	if len(r.Operations) != 1 || r.Operations[0].Action != "update" {
		t.Fatal(r)
	}
}

func TestRollbackFirstAndNewerState(t *testing.T) {
	home := syntheticHome(t)
	args := []string{"--source", "opencode", "--target", "claude-code", "--copy-skills"}
	r := runSync(t, 0, args...)
	a := answers{t: t}
	before := snapshot(t, home)
	a.run(0, "rollback", "--dry-run")
	a.run(3, "rollback", "--json")
	a.run(130, "rollback")
	if !reflect.DeepEqual(before, snapshot(t, home)) {
		t.Fatal("rollback preview or cancellation wrote")
	}
	a.run(0, "rollback", "--yes")
	for _, path := range r.Completed {
		if _, err := os.Lstat(path); !os.IsNotExist(err) {
			t.Fatal("still present", path, err)
		}
	}
	r = runSync(t, 0, append(args, "--dry-run")...)
	if len(r.Operations) != 2 {
		t.Fatal(r)
	}
}

func TestRollbackRangeRejectsEdits(t *testing.T) {
	home := syntheticHome(t)
	args := []string{"--source", "opencode", "--target", "claude-code", "--copy-skills"}
	first := runSync(t, 0, args...)
	id := filepath.Base(first.Backup)
	write := func(path, text string) {
		if err := os.WriteFile(filepath.Join(home, path), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(".config/opencode/agents/review.md", "---\ndescription: Review\nmode: subagent\n---\nEdited\n")
	runSync(t, 0, args...)
	write(".claude/agents/review.md", "local edit")
	before := snapshot(t, home)
	a := answers{t: t}
	a.run(3, "rollback", "--to", id, "--yes")
	a.run(3, "rollback", "--yes")
	if !reflect.DeepEqual(before, snapshot(t, home)) {
		t.Fatal("rejected rollback wrote")
	}
}
