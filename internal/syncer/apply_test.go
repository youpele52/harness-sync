package syncer

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"harness-sync/internal/inspection"
	"harness-sync/internal/model"
	"harness-sync/internal/securefs"
	"harness-sync/internal/state"
)

func optionsFixture(t *testing.T) Options {
	t.Helper()
	base := t.TempDir()
	source := filepath.Join(base, "source")
	if err := os.Mkdir(source, 0700); err != nil {
		t.Fatal(err)
	}
	return Options{Workers: 1, Input: inspection.Request{Source: "opencode", Roots: []string{source}, Skills: filepath.Join(source, "skills"), State: filepath.Join(base, "state"), Targets: []inspection.Target{{Name: "claude-code", Root: filepath.Join(base, "dest")}}, Agents: []string{"review"}, Rendered: []model.RenderedTarget{{Target: "claude", Agents: []model.RenderedAgent{{Name: "review", Content: "original"}}}}}}
}

func TestFailureAfterPublishKeepsPreviousManifestAndBlocksNextRun(t *testing.T) {
	o := optionsFixture(t)
	if r := Run(o); r.Status != "synced" {
		t.Fatal(r)
	}
	manifest := filepath.Join(o.Input.State, "manifest.json")
	old, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	o.Input.Rendered[0].Agents[0].Content = "new"
	o.Revalidate = func() error {
		data, err := os.ReadFile(filepath.Join(o.Input.Targets[0].Root, "agents/review.md"))
		if err != nil {
			return err
		}
		if string(data) == "new" {
			return errors.New("changed during sync")
		}
		return nil
	}
	r := Run(o)
	if r.Exit != 3 || r.Status != "incomplete" || len(r.Completed) != 1 {
		t.Fatal(r)
	}
	now, err := os.ReadFile(manifest)
	if err != nil || string(old) != string(now) {
		t.Fatal("manifest advanced on failure", err)
	}
	backup, err := os.ReadFile(filepath.Join(r.Backup, "item-000000"))
	if err != nil || string(backup) != "original" {
		t.Fatal("missing prior output", err)
	}
	if again := Run(o); again.Exit != 3 || !strings.Contains(strings.Join(again.Errors, ""), "interrupted sync") {
		t.Fatal(again)
	}
}

func TestStateLockAndForeignTargetProtectWholeRun(t *testing.T) {
	o := optionsFixture(t)
	if err := securefs.MkdirPrivate(o.Input.State); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(o.Input.State)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	lock, err := state.LockMutations(root)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if got := Run(o); got.Exit != 3 || got.Backup != "" {
		t.Fatal(got)
	}
	if _, err := os.Lstat(o.Input.Targets[0].Root); !os.IsNotExist(err) {
		t.Fatal("created target while locked")
	}
}

func TestSameContentForeignReplacementIsNotOwned(t *testing.T) {
	o := optionsFixture(t)
	if got := Run(o); got.Exit != 0 {
		t.Fatal(got)
	}
	path := filepath.Join(o.Input.Targets[0].Root, "agents/review.md")
	if err := os.Rename(path, path+".prior"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	if got := Run(o); got.Status != "conflict" || len(got.Completed) != 0 {
		t.Fatal(got)
	}
}

func TestSourceOverlapDoesNotCreateState(t *testing.T) {
	o := optionsFixture(t)
	o.Input.State = filepath.Join(o.Input.Roots[0], "state")
	if got := Run(o); got.Exit != 3 {
		t.Fatal(got)
	}
	if _, err := os.Lstat(o.Input.State); !os.IsNotExist(err) {
		t.Fatal("created state in source")
	}
}
