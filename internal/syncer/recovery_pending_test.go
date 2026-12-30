package syncer

import (
	"os"
	"path/filepath"
	"testing"

	"harness-sync/internal/plan"
	"harness-sync/internal/state"
)

func TestPendingCleanupVerifiesTheReviewedGeneration(t *testing.T) {
	for _, damage := range []string{"none", "output", "marker", "review"} {
		t.Run(damage, func(t *testing.T) {
			o := optionsFixture(t)
			r := Run(o)
			if r.Exit != 0 {
				t.Fatal(r)
			}
			data, err := os.ReadFile(filepath.Join(r.Backup, "changes.json"))
			if err != nil {
				t.Fatal(err)
			}
			marker := filepath.Join(o.Input.State, "sync-pending.json")
			if err = writeNew(marker, data); err != nil {
				t.Fatal(err)
			}
			pending, err := PendingRecovery(o.Input.State)
			if err != nil || pending == nil || pending.Eligibility != "cleanup" {
				t.Fatal(err, pending)
			}
			switch damage {
			case "output":
				err = os.WriteFile(r.Completed[0], []byte("edited"), 0600)
			case "marker":
				err = os.WriteFile(marker, []byte(`{}`), 0600)
			case "review":
				pending.Receipt.ID = token()
			}
			if err != nil {
				t.Fatal(err)
			}
			err = RecoverPending(o.Input.State, *pending)
			if damage != "none" {
				if err == nil {
					t.Fatal("accepted unreviewed cleanup")
				}
				if _, err = os.Stat(marker); err != nil {
					t.Fatal("marker lost", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if _, err = os.Lstat(marker); !os.IsNotExist(err) {
				t.Fatal(err)
			}
			if got := Run(o); got.Status != "clean" {
				t.Fatal(got)
			}
		})
	}
}

func TestPublicationGapRequiresStageAndDisplacement(t *testing.T) {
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
	var held string
	for i, e := range run.Events {
		if e.State == "displaced" {
			held = e.Path
		}
		if e.State == "observed" {
			run.Events = append(run.Events[:i:i], run.Events[i+1:]...)
			break
		}
	}
	actions, err := inversePlan(o.Input.State, run)
	if err != nil || len(actions) != 1 || !actions[0].Active {
		t.Fatal(actions, err)
	}
	if err = os.WriteFile(held, []byte("unrelated"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = inversePlan(o.Input.State, run); err == nil {
		t.Fatal("accepted unverified displacement")
	}
}

// The interrupted runs cover this only on NTFS, so check the evidence itself.
func TestPublicationGapAcceptsOnlyTheRenamedStage(t *testing.T) {
	dir := t.TempDir()
	output := func(name, identity, hash string) plan.ObservedOutput {
		return plan.ObservedOutput{Exists: true, Object: state.OwnedEntry{Destination: filepath.Join(dir, name), Kind: "file", Identity: identity, ContentSHA256: hash}}
	}
	const id = "windows:1:2:3:4:5"
	for name, c := range map[string]struct {
		now       plan.ObservedOutput
		leftStage bool
		want      bool
	}{
		"same identity":     {now: output("a.md", id, "new"), want: true},
		"new creation time": {now: output("a.md", "windows:1:2:3:9:9", "new"), want: true},
		"another file":      {now: output("a.md", "windows:1:2:8:4:5", "new")},
		"edited":            {now: output("a.md", "windows:1:2:3:9:9", "edited")},
		"stage still there": {now: output("a.md", "windows:1:2:3:9:9", "new"), leftStage: true},
	} {
		t.Run(name, func(t *testing.T) {
			staged := output(".hs-"+token(), id, "new")
			path := staged.Object.Destination
			if c.leftStage {
				if err := writeNew(path, []byte("new")); err != nil {
					t.Fatal(err)
				}
			}
			run := RecoveryRun{Receipt: RunReceipt{Ops: []plan.Intent{{Destination: c.now.Object.Destination, Action: "create", Kind: "file"}}, Before: []plan.ObservedOutput{{}}}}
			err := verifyInterruptedOutput(run, 0, c.now, ReceiptEvent{}, ReceiptEvent{State: "staged", Path: path, Observed: &staged})
			if (err == nil) != c.want {
				t.Fatal(err)
			}
		})
	}
}
