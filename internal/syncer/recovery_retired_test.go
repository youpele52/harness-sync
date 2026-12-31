package syncer

import (
	"os"
	"path/filepath"
	"testing"

	"harness-sync/internal/state"
)

func prunedGemini(t *testing.T) (o Options, path, parent string, prune Report) {
	t.Helper()
	emptyHome(t)
	base := t.TempDir()
	t.Setenv("GEMINI_CLI_HOME", base)
	o = optionsFixture(t)
	// Seed an owned, unmarked profile in the former native layout.
	root := o.Input.Targets[0].Root
	o.Input.Targets[0].Root = filepath.Join(base, ".gemini")
	path = mustRun(t, o).Completed[0]
	o.Input.Targets[0].Root = root
	parent = filepath.Base(mustRun(t, o).Backup)
	o.Input.Prune, o.AllTargets = true, true
	prune = mustRun(t, o)
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Fatal("Gemini profile not pruned", err)
	}
	return
}

func recoverCleanupMarker(t *testing.T, dir string) {
	t.Helper()
	pending, err := PendingRecovery(dir)
	if err != nil || pending == nil || pending.Eligibility != "cleanup" {
		t.Fatal(err, pending)
	}
	if err = RecoverPending(dir, *pending); err != nil {
		t.Fatal(err)
	}
}

func TestRetiredCleanupUsesRecordedHome(t *testing.T) {
	for _, mode := range []string{"undo", "range", "legacy-v1", "legacy-v2"} {
		t.Run(mode, func(t *testing.T) {
			o, path, parent, prune := prunedGemini(t)
			dir, id := o.Input.State, filepath.Base(prune.Backup)
			switch mode {
			case "legacy-v1", "legacy-v2":
				run, err := readRecoveryRun(dir, id)
				if err != nil {
					t.Fatal(err)
				}
				run.Receipt.Version, run.Receipt.Scopes = 1, nil
				if mode == "legacy-v2" {
					run.Receipt.Version = 2
					run.Receipt.Scopes = []receiptScope{{Target: o.Input.Targets[0].Name, Root: o.Input.Targets[0].Root}}
				}
				replaceReceipt(t, run.Receipt)
			case "undo":
				t.Setenv("GEMINI_CLI_HOME", "")
			case "range":
				o.Input.Rendered[0].Agents[0].Content = "later"
				mustRun(t, o)
				t.Setenv("GEMINI_CLI_HOME", t.TempDir())
			}
			if mode == "range" {
				plan, err := PlanRollbackRange(dir, parent)
				if err != nil {
					t.Fatal(err)
				}
				if err = ApplyRollbackRange(dir, plan); err != nil {
					t.Fatal(err)
				}
			} else {
				// Sync removes its marker; recreate it from the operation record.
				changes, err := os.ReadFile(filepath.Join(prune.Backup, "changes.json"))
				if err != nil {
					t.Fatal(err)
				}
				if err = writeNew(filepath.Join(dir, "sync-pending.json"), changes); err != nil {
					t.Fatal(err)
				}
				recoverCleanupMarker(t, dir)
				if err := UndoLatest(dir, id); err != nil {
					t.Fatal(err)
				}
			}
			t.Setenv("GEMINI_CLI_HOME", "")
			data, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
			if err != nil {
				t.Fatal(err)
			}
			manifest, err := state.ParseManifest(data)
			if err != nil {
				t.Fatal(err)
			}
			// Undo archives the marker instead of removing it.
			if err = os.Rename(filepath.Join(dir, "backups", manifest.Generation, "pending-complete.json"), filepath.Join(dir, "sync-pending.json")); err != nil {
				t.Fatal(err)
			}
			recoverCleanupMarker(t, dir)
			if data, err := os.ReadFile(path); err != nil || string(data) != "original" {
				t.Fatal("did not restore the original Gemini profile", err)
			}
		})
	}
}

func TestRetiredCleanupRejectsTamperedScope(t *testing.T) {
	for _, damage := range []string{"missing", "redirected", "selected", "downgraded"} {
		t.Run(damage, func(t *testing.T) {
			o, path, parent, prune := prunedGemini(t)
			dir, id := o.Input.State, filepath.Base(prune.Backup)
			run, err := readRecoveryRun(dir, id)
			if err != nil {
				t.Fatal(err)
			}
			r := run.Receipt
			for i, scope := range r.Scopes {
				if scope.Target != "gemini" {
					continue
				}
				switch damage {
				case "missing":
					r.Scopes = append(r.Scopes[:i], r.Scopes[i+1:]...)
				case "redirected":
					r.Scopes[i].Root = filepath.Join(t.TempDir(), ".gemini")
				case "selected":
					r.Targets = append(r.Targets, "gemini")
				case "downgraded":
					r.Version = 1
				}
				break
			}
			replaceReceipt(t, r)
			if _, err = PlanRollbackRange(dir, parent); err == nil {
				t.Fatal("accepted unverified cleanup in range")
			}
			if err = UndoLatest(dir, id); err == nil {
				t.Fatal("used current environment instead of recorded scope")
			}
			if _, err = os.Lstat(path); !os.IsNotExist(err) {
				t.Fatal("restored unverified cleanup", err)
			}
		})
	}
}
