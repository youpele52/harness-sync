package syncer

import (
	"os"
	"path/filepath"
	"testing"

	"harness-sync/internal/state"
)

func TestReusedRootCannotReplaceOrPruneKiroProfile(t *testing.T) {
	for _, action := range []string{"update", "prune"} {
		t.Run(action, func(t *testing.T) {
			o, dir := kiroOptions(t)
			mustRun(t, o)
			path := filepath.Join(dir, "review.md")
			if err := writeNew(filepath.Join(dir, "review.json"), []byte(rivalJSON)); err != nil {
				t.Fatal(err)
			}
			o.Input.Targets[0].Name = "claude-code"
			o.Input.Rendered[0].Target = "claude"
			o.Input.Rendered[0].Agents[0].Content = "Claude profile"
			o.Input.Routes = nil
			if action == "prune" {
				o.Input.Prune = true
				o.Input.Agents[0] = "next"
				o.Input.Rendered[0].Agents[0].Name = "next"
			}
			for _, dry := range []bool{true, false} {
				o.DryRun = dry
				r := Run(o)
				if r.Status != "conflict" || r.Backup != "" || len(r.Conflicts) != 1 || r.Conflicts[0].Destination != path {
					t.Fatalf("allowed %s through another harness: %+v", action, r)
				}
			}
			if data, err := os.ReadFile(path); err != nil || string(data) != kiroReview {
				t.Fatal("changed Kiro profile", err)
			}
		})
	}
}

func TestPendingCleanupAfterMixedVersionRollback(t *testing.T) {
	o := optionsFixture(t)
	start := mustRun(t, o)
	o.Input.Rendered[0].Agents[0].Content = "updated"
	mustRun(t, o)
	o.Input.Targets[0].Name = "kiro"
	o.Input.Targets[0].Root = t.TempDir()
	o.Input.Rendered[0].Target = "kiro"
	o.Input.Rendered[0].Agents[0].Content = kiroReview
	if err := o.Input.PlanRoutes(); err != nil {
		t.Fatal(err)
	}
	kiro := mustRun(t, o)
	dir := o.Input.State
	reviewed, err := PlanRollbackRange(dir, filepath.Base(start.Backup))
	if err != nil {
		t.Fatal(err)
	}
	if err = ApplyRollbackRange(dir, reviewed); err != nil {
		t.Fatal(err)
	}
	// Recreate the interruption between manifest publication and marker cleanup.
	data, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	manifest, err := state.ParseManifest(data)
	if err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(dir, "sync-pending.json")
	if err = os.Rename(filepath.Join(dir, "backups", manifest.Generation, "pending-complete.json"), marker); err != nil {
		t.Fatal(err)
	}
	pending, err := PendingRecovery(dir)
	if err != nil || pending == nil || pending.Eligibility != "cleanup" {
		t.Fatal("rollback could not verify both scopes", pending, err)
	}
	if err = RecoverPending(dir, *pending); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(start.Completed[0]); err != nil || string(data) != "original" {
		t.Fatal("Claude profile not restored", err)
	}
	if _, err = os.Lstat(kiro.Completed[0]); !os.IsNotExist(err) {
		t.Fatal("Kiro publication survived rollback", err)
	}
}
