package syncer

import (
	"os"
	"path/filepath"
	"testing"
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
