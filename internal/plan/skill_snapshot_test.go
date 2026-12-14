//go:build darwin || linux || windows

package plan

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPortableSkillSnapshot(t *testing.T) {
	root := t.TempDir()
	write := func(name, value string) {
		t.Helper()
		p := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("one/SKILL.md", "x")
	write("two/SKILL.md", "x")
	write("one/scripts/example", "original")
	write("excluded/SKILL.md", "ignore")
	first, err := SnapshotSkills(root, []string{"two", "one"})
	if err != nil || first.Entries != 6 || first.Bytes != 10 || first.Count != 2 {
		t.Fatalf("%+v %v", first, err)
	}
	write("excluded/SKILL.md", "changed")
	next, err := SnapshotSkills(root, []string{"one", "two"})
	if err != nil || *first != *next {
		t.Fatalf("unexpected drift: %+v %v", next, err)
	}
	write("one/scripts/example", "modified")
	changed, err := SnapshotSkills(root, []string{"one", "two"})
	if err != nil || changed.Digest == first.Digest {
		t.Fatal("same-size asset edit not detected", err)
	}
	for _, names := range [][]string{{"one", "one"}, {"../escape"}, {"missing"}} {
		if _, err := SnapshotSkills(root, names); err == nil {
			t.Fatal("accepted", names)
		}
	}
	if err := os.Symlink(filepath.Join(root, "excluded"), filepath.Join(root, "one/foreign")); err != nil {
		t.Skip(err)
	}
	if _, err := SnapshotSkills(root, []string{"one"}); err == nil {
		t.Fatal("accepted a supporting symlink")
	}
}

func TestAssetTraversalBudget(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "example"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "example/SKILL.md"), []byte("abc"), 0600); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	for _, tc := range []struct {
		entries int
		bytes   int64
		ok      bool
	}{{2, 3, true}, {1, 3, false}, {2, 2, false}} {
		var entries []Entry
		budget := snapshotBudget{remaining: tc.entries, bytes: tc.bytes}
		err := snapshotDirectory(root, "example", &entries, &budget)
		if (err == nil) != tc.ok {
			t.Fatalf("%+v: %v", tc, err)
		}
	}
}
