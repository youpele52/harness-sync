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

func TestFailureAfterPublishRestoresVerifiedPriorState(t *testing.T) {
	o := optionsFixture(t)
	if r := Run(o); r.Status != "synced" {
		t.Fatal(r)
	}
	path := filepath.Join(o.Input.Targets[0].Root, "agents/review.md")
	o.Input.Rendered[0].Agents[0].Content = "new"
	o.Revalidate = func() error {
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if string(data) == "new" {
			return errors.New("changed during sync")
		}
		return nil
	}
	r := Run(o)
	if r.Exit != 3 || r.Status != "rolled_back" || len(r.Completed) != 1 || !strings.Contains(strings.Join(r.Errors, " "), "changed during sync") {
		t.Fatal(r)
	}
	for _, file := range []string{path, filepath.Join(r.Backup, "item-000000")} {
		data, err := os.ReadFile(file)
		if err != nil || string(data) != "original" {
			t.Fatal(file, err)
		}
	}
	marker := filepath.Join(o.Input.State, "sync-pending.json")
	if _, err := os.Lstat(marker); !os.IsNotExist(err) {
		t.Fatal("rollback left marker", err)
	}
	// Replay a stop after the restored manifest was published but before
	// marker cleanup. The failed run's ID must not imply a successful sync.
	if err := os.Rename(filepath.Join(r.Backup, "pending-complete.json"), marker); err != nil {
		t.Fatal(err)
	}
	recoverCleanupMarker(t, o.Input.State)
	if run, err := PreviewRollback(o.Input.State, filepath.Base(r.Backup)); err != nil || run.Outcome != "rolled_back" {
		t.Fatalf("recovered outcome %q: %v", run.Outcome, err)
	}
	o.Revalidate = nil
	o.DryRun = true
	if again := Run(o); again.Exit != 0 || len(again.Operations) != 1 || again.Operations[0].Action != "update" {
		t.Fatalf("restored identity was not recognized: %+v", again)
	}
}

func TestFailureWithExternalEditKeepsEvidence(t *testing.T) {
	o := optionsFixture(t)
	if r := Run(o); r.Exit != 0 {
		t.Fatal(r)
	}
	path := filepath.Join(o.Input.Targets[0].Root, "agents/review.md")
	manifest := filepath.Join(o.Input.State, "manifest.json")
	old, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	o.Input.Rendered[0].Agents[0].Content = "new"
	o.Revalidate = func() error {
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if string(data) == "new" {
			if err = os.WriteFile(path, []byte("external"), 0600); err != nil {
				return err
			}
			return errors.New("external edit")
		}
		return nil
	}
	r := Run(o)
	if r.Exit != 3 || r.Status != "recovery_required" {
		t.Fatal(r)
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != "external" {
		t.Fatal("foreign content lost", err)
	}
	if got, err := os.ReadFile(manifest); err != nil || string(got) != string(old) {
		t.Fatal("manifest advanced", err)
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
