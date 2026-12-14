package plan

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestWindowsCopyTreeCandidateIsDeterministicAndReadOnly(t *testing.T) {
	base := t.TempDir()
	source, target := filepath.Join(base, "source"), filepath.Join(base, "target")
	if err := os.MkdirAll(filepath.Join(source, "nested"), 0700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(source, "nested", "asset.txt")
	if err := os.WriteFile(file, []byte("source bytes"), 0600); err != nil {
		t.Fatal(err)
	}
	snapshot, err := SnapshotSource(source)
	if err != nil {
		t.Fatal(err)
	}
	first, err := PlanWindowsCopyTree(source, target, snapshot)
	if err != nil || first.ReadyForApply || len(first.Directories) != 2 || len(first.Files) != 1 || first.Files[0].Destination != filepath.Join(target, "nested", "asset.txt") {
		t.Fatalf("candidate %+v: %v", first, err)
	}
	reversed := append([]Entry{}, snapshot...)
	for i, j := 0, len(reversed)-1; i < j; i, j = i+1, j-1 {
		reversed[i], reversed[j] = reversed[j], reversed[i]
	}
	second, err := PlanWindowsCopyTree(source, target, reversed)
	if err != nil || !reflect.DeepEqual(first, second) {
		t.Fatalf("order changed candidate: %+v %v", second, err)
	}
	if _, err := os.Lstat(target); !os.IsNotExist(err) {
		t.Fatalf("target created: %v", err)
	}
	data, err := os.ReadFile(file)
	if err != nil || string(data) != "source bytes" {
		t.Fatalf("source changed: %v", err)
	}
}

func TestWindowsCopyTreeRejectsUnsafeSnapshotPaths(t *testing.T) {
	base := t.TempDir()
	source, target := filepath.Join(base, "source"), filepath.Join(base, "target")
	if err := os.Mkdir(source, 0700); err != nil {
		t.Fatal(err)
	}
	fileValue := "file:0600:" + strings.Repeat("a", 64)
	for _, entries := range [][]Entry{
		{{Path: ".", Value: "directory:0700"}, {Path: "CON.txt", Value: fileValue}},
		{{Path: ".", Value: "directory:0700"}, {Path: "bad.", Value: fileValue}},
		{{Path: ".", Value: "directory:0700"}, {Path: "bad:name", Value: fileValue}},
		{{Path: ".", Value: "directory:0700"}, {Path: "Foo", Value: fileValue}, {Path: "foo", Value: fileValue}},
		{{Path: ".", Value: "directory:0700"}, {Path: "missing/child", Value: fileValue}},
		{{Path: ".", Value: "directory:0700"}, {Path: "link", Value: "symlink:foreign"}},
		{{Path: "../escape", Value: fileValue}},
	} {
		if _, err := PlanWindowsCopyTree(source, target, entries); err == nil {
			t.Fatalf("unsafe snapshot accepted: %+v", entries)
		}
	}
	if _, err := PlanWindowsCopyTree(source, filepath.Join(source, "nested"), []Entry{{Path: ".", Value: "directory:0700"}}); err == nil {
		t.Fatal("overlapping copy roots accepted")
	}
}
