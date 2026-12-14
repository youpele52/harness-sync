package claude

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func put(t *testing.T, root, name, data string) {
	t.Helper()
	file := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestInspectUserSourceAndReportNonportableItems(t *testing.T) {
	root := t.TempDir()
	put(t, root, "skills/example/SKILL.md", "---\nname: example\ndescription: Example skill\n---\nPrompt\n")
	put(t, root, "skills/plain/SKILL.md", "Claude accepts no frontmatter here.\n")
	put(t, root, "skills/example/reference.txt", "unchanged supporting asset")
	put(t, root, "agents/custom-filename.md", "---\nname: reviewer\ndescription: Review changes\n---\nReview\n")
	put(t, root, "agents/incomplete.md", "---\nname: incomplete\n---\nNo description\n")
	before, err := os.ReadFile(filepath.Join(root, "skills", "example", "reference.txt"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := Inspect(root)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.Skills, []string{"example"}) || !reflect.DeepEqual(got.Agents, []string{"reviewer"}) || len(got.Issues) != 2 || len(got.Warnings) == 0 {
		t.Fatalf("inventory: %+v", got)
	}
	after, err := os.ReadFile(filepath.Join(root, "skills", "example", "reference.txt"))
	if err != nil || string(before) != string(after) {
		t.Fatal("source modified")
	}
}

func TestInspectRejectsGeneratedAndMissingSources(t *testing.T) {
	root := t.TempDir()
	put(t, root, "agents/review.md", "---\nname: review\ndescription: Example\n---\n<!-- harness-sync:managed version=2 target=claude source=agents/review.md -->\n")
	if _, err := Inspect(root); err == nil || !strings.Contains(err.Error(), "generated") {
		t.Fatalf("error %v", err)
	}
	if _, err := Inspect(filepath.Join(root, "missing")); err == nil {
		t.Fatal("missing source accepted")
	}
}

func TestInspectDoesNotImportManagedSymlink(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "skills"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(t.TempDir(), filepath.Join(root, "skills", "linked")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	got, err := Inspect(root)
	if err != nil || len(got.Skills) != 0 || len(got.Issues) != 1 || !strings.Contains(got.Issues[0].Reason, "not imported") {
		t.Fatalf("inventory %+v: %v", got, err)
	}
}
