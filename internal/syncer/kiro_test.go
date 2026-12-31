package syncer

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"harness-sync/internal/model"
)

const kiroReview = "---\nname: review\ndescription: Check work\n---\n\n<!-- harness-sync:managed version=2 target=kiro source=agents/review.md -->\n\nReview.\n"
const rivalJSON = `{"name":"review","prompt":"Private rival"}`

func kiroOptions(t *testing.T) (Options, string) {
	t.Helper()
	o := optionsFixture(t)
	o.Input.Targets[0].Name = "kiro"
	o.Input.Rendered[0].Target = "kiro"
	o.Input.Rendered[0].Agents[0].Content = kiroReview
	if err := o.Input.PlanRoutes(); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(o.Input.Targets[0].Root, "agents")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	return o, dir
}

func TestKiroAlternateConflictsProtectBothPaths(t *testing.T) {
	for file, body := range map[string]string{
		"review.json": rivalJSON,
		"alias.json":  rivalJSON,
		"alias.md":    "---\nname: review\n---\nPrivate rival",
		"broken.json": `{"name":"other","name":"review","prompt":"Private rival"}`,
	} {
		t.Run(file, func(t *testing.T) {
			o, dir := kiroOptions(t)
			path := filepath.Join(dir, file)
			if err := writeNew(path, []byte(body)); err != nil {
				t.Fatal(err)
			}
			for _, preview := range []bool{true, false} {
				o.DryRun = preview
				r := Run(o)
				if r.Status != "conflict" || r.Backup != "" || len(r.Conflicts) != 1 || r.Conflicts[0].Destination != path || !strings.Contains(r.Conflicts[0].Reason, filepath.Join(dir, "review.md")) || strings.Contains(r.Conflicts[0].Reason, "Private") {
					t.Fatalf("unsafe or uninformative conflict: %+v", r)
				}
			}
			if data, err := os.ReadFile(path); err != nil || string(data) != body {
				t.Fatal("competing profile changed", err)
			}
		})
	}
}

func TestKiroRechecksMembershipAndFileIdentityUnderLock(t *testing.T) {
	for _, mode := range []string{"arrival", "swap", "linked"} {
		t.Run(mode, func(t *testing.T) {
			o, dir := kiroOptions(t)
			other := filepath.Join(dir, "other.json")
			if err := writeNew(other, []byte(`{"name":"other","prompt":"unrelated"}`)); err != nil {
				t.Fatal(err)
			}
			o.Confirm = func(Report) error {
				switch mode {
				case "arrival":
					return writeNew(filepath.Join(dir, "review.json"), []byte(rivalJSON))
				case "swap":
					replaceSame(t, other)
				case "linked":
					if err := os.Symlink(other, filepath.Join(dir, "review.json")); err != nil {
						t.Skip(err)
					}
				}
				return nil
			}
			if got := Run(o); got.Exit != 3 || got.Backup != "" || !strings.Contains(strings.Join(got.Errors, " "), "Kiro") {
				t.Fatalf("missed changed alternative: %+v", got)
			}
			if _, err := os.Lstat(filepath.Join(dir, "review.md")); !os.IsNotExist(err) {
				t.Fatal("published after alternate changed", err)
			}
		})
	}
}

func TestKiroImportRespectsJSONAndProtectsEditableCopyOnUndo(t *testing.T) {
	o, dir := kiroOptions(t)
	o.Copy, o.ImportInto = true, "kiro"
	o.ImportRoots = []string{o.Input.Targets[0].Root}
	rival := filepath.Join(dir, "review.json")
	if err := writeNew(rival, []byte(rivalJSON)); err != nil {
		t.Fatal(err)
	}
	if got := Run(o); got.Status != "conflict" || got.Backup != "" {
		t.Fatalf("import crossed a rival: %+v", got)
	}
	if err := os.Rename(rival, filepath.Join(t.TempDir(), "old.json")); err != nil {
		t.Fatal(err)
	}
	r := mustRun(t, o)
	path := filepath.Join(dir, "review.md")
	data, err := os.ReadFile(path)
	if err != nil || strings.Contains(string(data), "harness-sync:managed") {
		t.Fatal("expected editable import", err)
	}
	if err := writeNew(rival, []byte(rivalJSON)); err != nil {
		t.Fatal(err)
	}
	if err := UndoLatest(o.Input.State, filepath.Base(r.Backup)); err == nil || !strings.Contains(err.Error(), rival) {
		t.Fatal("import undo missed rival", err)
	}
	if now, err := os.ReadFile(path); err != nil || string(now) != string(data) {
		t.Fatal("import changed despite conflict", err)
	}
}

func TestKiroPruneUndoAndRangeCheckRivals(t *testing.T) {
	o, dir := kiroOptions(t)
	start := mustRun(t, o)
	o.Input.Prune = true
	o.Input.Agents = []string{"next"}
	o.Input.Rendered[0].Agents = []model.RenderedAgent{{Name: "next", Content: strings.ReplaceAll(kiroReview, "review", "next")}}
	if err := o.Input.PlanRoutes(); err != nil {
		t.Fatal(err)
	}
	prune := mustRun(t, o)
	state := o.Input.State
	reviewed, err := PlanRollbackRange(state, filepath.Base(start.Backup))
	if err != nil {
		t.Fatal(err)
	}
	rival := filepath.Join(dir, "review.json")
	if err = writeNew(rival, []byte(rivalJSON)); err != nil {
		t.Fatal(err)
	}
	if err = UndoLatest(state, filepath.Base(prune.Backup)); err == nil || !strings.Contains(err.Error(), rival) {
		t.Fatal("undo missed late JSON", err)
	}
	if err = ApplyRollbackRange(state, reviewed); err == nil {
		t.Fatal("range crossed late JSON")
	}
	if _, err = os.Stat(filepath.Join(dir, "next.md")); err != nil {
		t.Fatal("changed another path before detecting rival", err)
	}
	if err = os.Rename(rival, filepath.Join(t.TempDir(), "rival.json")); err != nil {
		t.Fatal(err)
	}
	if err = ApplyRollbackRange(state, reviewed); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(filepath.Join(dir, "review.md")); err != nil || string(data) != kiroReview {
		t.Fatal("pruned profile was not restored", err)
	}
}

func TestKiroRivalDuringCompensationAndPendingRestore(t *testing.T) {
	o, dir := kiroOptions(t)
	mustRun(t, o)
	path, rival := filepath.Join(dir, "review.md"), filepath.Join(dir, "review.json")
	o.Input.Rendered[0].Agents[0].Content += "Updated.\n"
	o.Revalidate = func() error {
		data, err := os.ReadFile(path)
		if err == nil && strings.Contains(string(data), "Updated.") {
			if err = writeNew(rival, []byte(rivalJSON)); err != nil {
				return err
			}
			return errors.New("source changed")
		}
		return err
	}
	r := Run(o)
	if r.Status != "recovery_required" {
		t.Fatal(r)
	}
	if data, err := os.ReadFile(path); err != nil || !strings.Contains(string(data), "Updated.") {
		t.Fatal("compensation withdrew a competing definition", err)
	}
	if err := os.Rename(rival, filepath.Join(t.TempDir(), "first.json")); err != nil {
		t.Fatal(err)
	}
	pending, err := PendingRecovery(o.Input.State)
	if err != nil || pending == nil {
		t.Fatal(err)
	}
	previous := recoveryIntervene
	t.Cleanup(func() { recoveryIntervene = previous })
	recoveryIntervene = func(phase, file string) error {
		if phase == "before-publication" && file == path {
			return writeNew(rival, []byte(rivalJSON))
		}
		return nil
	}
	if err = RecoverPending(o.Input.State, *pending); err == nil || !strings.Contains(err.Error(), rival) {
		t.Fatal("recovery published alongside a new rival", err)
	}
	if _, err = os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("restored into occupied name", err)
	}
	if data, err := os.ReadFile(rival); err != nil || string(data) != rivalJSON {
		t.Fatal("JSON was lost", err)
	}
	for _, evidence := range []string{filepath.Join(o.Input.State, "sync-pending.json"), filepath.Join(r.Backup, "item-000000")} {
		if _, err = os.Stat(evidence); err != nil {
			t.Fatal("lost recovery evidence", err)
		}
	}
}

func TestRollbackVerifiesEarlierTargetBeforeCollapsingPath(t *testing.T) {
	for _, damage := range []string{"missing", "altered", "scope"} {
		t.Run(damage, func(t *testing.T) {
			o, _ := kiroOptions(t)
			start := mustRun(t, o)
			o.Input.Rendered[0].Agents[0].Content += "Second.\n"
			middle := mustRun(t, o)
			o.Input.Rendered[0].Agents[0].Content += "Third.\n"
			mustRun(t, o)
			run, err := readRecoveryRun(o.Input.State, filepath.Base(middle.Backup))
			if err != nil {
				t.Fatal(err)
			}
			if run.Receipt.Version != receiptVersion || len(run.Receipt.Scopes) != 1 || run.Receipt.Scopes[0].Target != "kiro" {
				t.Fatal("Kiro receipt is missing its output scope")
			}
			switch damage {
			case "missing":
				run.Receipt.Ops[0].Target = ""
			case "altered":
				run.Receipt.Ops[0].Target = "claude-code"
			case "scope":
				run.Receipt.Scopes[0].Root = t.TempDir()
			}
			replaceReceipt(t, run.Receipt)
			if _, err := PlanRollbackRange(o.Input.State, filepath.Base(start.Backup)); err == nil {
				t.Fatal("accepted contradictory older operation")
			}
		})
	}
}

func TestRollbackRangeRejectsTwoTargetsSharingACustomPath(t *testing.T) {
	o := optionsFixture(t)
	o.Input.Rendered[0].Agents[0].Content = "---\nname: review\n---\nOriginal\n"
	start := mustRun(t, o)
	o.Input.Rendered[0].Agents[0].Content += "Second.\n"
	mustRun(t, o)
	// Simulate a historical cross-target publication. Today's planner
	// refuses to replace an unmarked Claude profile as a Kiro profile.
	o.Input.Rendered[0].Agents[0].Content = kiroReview
	last := mustRun(t, o)
	run, err := readRecoveryRun(o.Input.State, filepath.Base(last.Backup))
	if err != nil {
		t.Fatal(err)
	}
	run.Receipt.Version = receiptVersion
	run.Receipt.Targets = []string{"kiro"}
	run.Receipt.Scopes = []receiptScope{{Target: "kiro", Root: o.Input.Targets[0].Root}}
	run.Receipt.Ops[0].Target = "kiro"
	replaceReceipt(t, run.Receipt)
	changes := filepath.Join(last.Backup, "changes.json")
	data, err := os.ReadFile(changes)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(changes, []byte(strings.ReplaceAll(string(data), `"claude-code"`, `"kiro"`)), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := PlanRollbackRange(o.Input.State, filepath.Base(start.Backup)); err == nil || !strings.Contains(err.Error(), "ambiguous target") {
		t.Fatal("collapsed two distinct harnesses into one inverse", err)
	}
	if data, err := os.ReadFile(last.Completed[0]); err != nil || string(data) != kiroReview {
		t.Fatal("lost latest publication", err)
	}
}

func TestLegacyUndoUsesExistingTargetEvidence(t *testing.T) {
	o := optionsFixture(t)
	r := mustRun(t, o)
	id := filepath.Base(r.Backup)
	run, err := readRecoveryRun(o.Input.State, id)
	if err != nil {
		t.Fatal(err)
	}
	if run.Receipt.Version != 1 || len(run.Receipt.Scopes) != 0 {
		t.Fatal("an existing-only run changed the legacy receipt format")
	}
	if err := UndoLatest(o.Input.State, id); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(r.Completed[0]); !os.IsNotExist(err) {
		t.Fatal("legitimate legacy receipt could not undo", err)
	}
}

func replaceReceipt(t *testing.T, r RunReceipt) {
	t.Helper()
	data, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(r.Backup, "receipt.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
}
