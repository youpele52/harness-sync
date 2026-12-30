package syncer

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"harness-sync/internal/plan"
	"harness-sync/internal/skillcopy"
)

func TestFailedStageLeavesTheHarnessFolder(t *testing.T) {
	for _, test := range []struct{ name, kind, problem string }{
		{"partial copy", "copy", "symlink or special file"},
		{"wrong copy digest", "copy", "differs from plan"},
		{"wrong file digest", "file", "differs from plan"},
	} {
		t.Run(test.name, func(t *testing.T) {
			o, source, copied := renamedSkill(t)
			dir := filepath.Dir(filepath.Dir(copied))
			backup := t.TempDir()
			writeFixture(t, filepath.Join(dir, ".hs-other", "SKILL.md"))
			op := plan.Intent{Action: "create", Kind: test.kind, Value: "wrong", Destination: filepath.Dir(copied)}
			if test.name == "partial copy" {
				if err := os.Symlink("SKILL.md", filepath.Join(source, "link")); err != nil {
					t.Skip(err)
				}
			}
			b := &batch{Options: o, report: &Report{Backup: backup}, observed: map[string]plan.ObservedOutput{}, payload: map[string][]byte{op.Destination: []byte("x")}, copies: map[string]skillcopy.Source{op.Destination: {Path: source, Name: "plan-custom"}}}
			if _, err := b.perform(op); err == nil || !strings.Contains(err.Error(), test.problem) || strings.Contains(err.Error(), "stay at") {
				t.Fatal(err)
			}
			if left := entryNames(t, dir); !slices.Equal(left, []string{".hs-other"}) {
				t.Fatal("left in the harness's folder:", left)
			}
			if kept := entryNames(t, backup); len(kept) != 1 || !strings.HasPrefix(kept[0], "unpublished-") {
				t.Fatal(kept)
			}
		})
	}
}

func TestDiscardStageTouchesOnlyItsOwn(t *testing.T) {
	dir := t.TempDir()
	stage := filepath.Join(dir, ".hs-stage")
	if err := os.Mkdir(stage, 0700); err != nil {
		t.Fatal(err)
	}
	created, err := os.Lstat(stage)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Rename(stage, stage+"-moved"); err != nil {
		t.Fatal(err)
	}
	b := &batch{report: &Report{Backup: t.TempDir()}}
	if err = b.discardStage(stage, "copy", created); err != nil {
		t.Fatal("a missing stage needs no cleanup:", err)
	}
	writeFixture(t, filepath.Join(stage, "SKILL.md"))
	if err = b.discardStage(stage, "copy", created); err == nil || !strings.Contains(err.Error(), "stay at "+stage) {
		t.Fatal(err)
	}
	if _, err = os.Stat(filepath.Join(stage, "SKILL.md")); err != nil {
		t.Fatal("removed another item", err)
	}

	// Without a usable backup folder, a verified stage is deleted.
	created, err = os.Lstat(stage)
	if err != nil {
		t.Fatal(err)
	}
	b.report.Backup = filepath.Join(dir, "missing")
	if err = b.discardStage(stage, "copy", created); err != nil {
		t.Fatal(err)
	}
	if left := entryNames(t, dir); !slices.Equal(left, []string{".hs-stage-moved"}) {
		t.Fatal(left)
	}
}

func writeFixture(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
}

func entryNames(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}
