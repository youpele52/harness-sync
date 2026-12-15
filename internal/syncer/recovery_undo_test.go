package syncer

import (
	"os"
	"path/filepath"
	"testing"

	"harness-sync/internal/securefs"
	"harness-sync/internal/state"
)

func TestUndoLatestRestoresPriorOutputAndFreshManifestIdentity(t *testing.T) {
	o := optionsFixture(t)
	if r := Run(o); r.Exit != 0 {
		t.Fatal(r)
	}
	o.Input.Rendered[0].Agents[0].Content = "updated"
	r := Run(o)
	if r.Exit != 0 {
		t.Fatal(r)
	}
	if err := UndoLatest(o.Input.State, filepath.Base(r.Backup)); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(o.Input.Targets[0].Root, "agents", "review.md")
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "original" {
		t.Fatalf("output not restored: %q, %v", data, err)
	}
	root, err := securefs.OpenRoot(o.Input.State)
	if err != nil {
		t.Fatal(err)
	}
	manifest, err := state.ReadManifest(root)
	root.Close()
	if err != nil || manifest == nil {
		t.Fatalf("restored manifest missing: %v", err)
	}
	observed, err := observe(path, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(manifest.Entries) != 1 || manifest.Entries[0].Identity != observed.Object.Identity {
		t.Fatalf("manifest identity not rebuilt: %+v", manifest.Entries)
	}
}

func TestFirstRunUndoRemovesManifestWithoutDeletingIt(t *testing.T) {
	o := optionsFixture(t)
	r := Run(o)
	if r.Exit != 0 {
		t.Fatal(r)
	}
	if err := UndoLatest(o.Input.State, filepath.Base(r.Backup)); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(o.Input.Targets[0].Root, "agents", "review.md")); !os.IsNotExist(err) {
		t.Fatalf("created output remains: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(o.Input.State, "manifest.json")); !os.IsNotExist(err) {
		t.Fatalf("first-run manifest remains: %v", err)
	}
}

func TestInverseStopsWhenSlotChangesAtMutationBoundary(t *testing.T) {
	for _, phase := range []string{"before-displacement", "after-displacement", "before-publication"} {
		t.Run(phase, func(t *testing.T) {
			o := optionsFixture(t)
			if r := Run(o); r.Exit != 0 {
				t.Fatal(r)
			}
			o.Input.Rendered[0].Agents[0].Content = "updated"
			r := Run(o)
			if r.Exit != 0 {
				t.Fatal(r)
			}
			run, err := readRecoveryRun(o.Input.State, filepath.Base(r.Backup))
			if err != nil {
				t.Fatal(err)
			}
			actions, err := inversePlan(o.Input.State, run)
			if err != nil {
				t.Fatal(err)
			}
			path := actions[0].Intent.Destination
			foreign := path + ".test-foreign"
			recoveryIntervene = func(at, got string) error {
				if at != phase || got != path {
					return nil
				}
				if phase == "before-displacement" {
					if err := os.Rename(path, foreign); err != nil {
						return err
					}
					return os.WriteFile(path, []byte("foreign"), 0600)
				}
				return os.WriteFile(path, []byte("foreign"), 0600)
			}
			defer func() { recoveryIntervene = func(string, string) error { return nil } }()
			if err = applyInverseAction(run, &actions[0]); err == nil {
				t.Fatal("inverse crossed an intervention")
			}
			if phase == "before-displacement" {
				if data, e := os.ReadFile(foreign); e != nil || string(data) != "updated" {
					t.Fatalf("prior postimage lost: %q %v", data, e)
				}
			}
			if data, e := os.ReadFile(path); e == nil && string(data) != "foreign" {
				t.Fatalf("unexpected occupied slot: %q", data)
			}
			if phase != "before-displacement" {
				if data, e := os.ReadFile(path); e != nil || string(data) != "foreign" {
					t.Fatalf("intervening object lost: %q %v", data, e)
				}
			}
			matches, _ := filepath.Glob(filepath.Join(run.Receipt.Backup, ".hs-recovery-*"))
			if len(matches) == 0 {
				t.Fatal("displaced object was not preserved")
			}
		})
	}
}
