package syncer

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"harness-sync/internal/plan"
	"harness-sync/internal/skillcopy"
	"harness-sync/internal/state"
)

// Recovery records each step before it moves anything. A process that is
// killed between the two then leaves enough evidence to continue later.
const (
	stateDisplacing        = "displacing"
	stateWithdrawing       = "withdrawing"
	stateRestoring         = "restoring"
	stateManifestRestoring = "manifest-restoring"
)

// writeRecord publishes a complete record or none, unlike writeNew. The
// unfinished file stays in the run's backup folder, where nothing reads it.
func writeRecord(backup, path string, data []byte) error {
	stage := filepath.Join(backup, ".hs-record-"+token())
	if err := writeNew(stage, data); err != nil {
		return err
	}
	return exclusive(stage, path)
}

// recordRestoreStep covers unfinished runs only. The undo of a finished run
// has its own receipt.
func recordRestoreStep(run RecoveryRun, index int, state, path string, observed plan.ObservedOutput) error {
	if !run.pending {
		return nil
	}
	return recordReceiptEvent(run.Receipt.BackupRoot(), run.Receipt.ID, ReceiptEvent{OperationID: fmt.Sprintf("%06d", index), State: state, Path: path, Observed: &observed})
}

// restoreProgress is what an earlier recovery of the same run had started.
type restoreProgress struct{ withdrawn, restored ReceiptEvent }

func (p *restoreProgress) add(event ReceiptEvent) {
	switch event.State {
	case stateWithdrawing:
		p.withdrawn = event
	case stateRestoring:
		p.restored = event
	}
}

// done reports whether the original is back. NTFS can change the identity on
// rename, so the evidence is the recorded stage that is no longer there.
func (p restoreProgress) done(op plan.Intent, before plan.ObservedOutput) (plan.ObservedOutput, bool) {
	stage := p.restored.Path
	if !before.Exists || stage == "" || filepath.Dir(stage) != filepath.Dir(op.Destination) {
		return plan.ObservedOutput{}, false
	}
	if _, err := os.Lstat(stage); !errors.Is(err, os.ErrNotExist) {
		return plan.ObservedOutput{}, false
	}
	now, err := observe(op.Destination, before.Object.Kind == "copy")
	return now, err == nil && matchesBackup(now, before.Object)
}

// removed reports whether the output of the run is already set aside.
func (p restoreProgress) removed(run RecoveryRun, op plan.Intent, now plan.ObservedOutput) bool {
	event := p.withdrawn
	if now.Exists || event.Observed == nil || !event.Observed.Exists || filepath.Dir(event.Path) != run.Receipt.Backup {
		return false
	}
	held, err := observe(event.Path, op.Kind == "copy")
	return err == nil && sameEvidence(held, *event.Observed)
}

// manifestRestored reports whether recovery had finished everything except
// clearing the marker.
func manifestRestored(stateDir string, run RecoveryRun) bool {
	want := ""
	for _, event := range run.Events {
		if event.State == stateManifestRestoring {
			want = event.Detail
		}
	}
	if want == "" {
		return false
	}
	data, err := readFile(filepath.Join(stateDir, "manifest.json"))
	return err == nil && digest(data) == want
}

// checkRestored verifies the outputs that recovery had put back.
func checkRestored(stateDir string, run RecoveryRun) error {
	data, err := readFile(filepath.Join(stateDir, "manifest.json"))
	if err != nil {
		return err
	}
	manifest, err := state.ParseManifest(data)
	if err != nil {
		return err
	}
	objects := manifestObjects(manifest)
	for i, op := range run.Receipt.Ops {
		before := run.Receipt.Before[i]
		now, err := observe(op.Destination, before.Object.Kind == "copy")
		if err != nil || now.Exists != before.Exists || now.Exists && !matchesBackup(now, before.Object) {
			return fmt.Errorf("cannot verify restored output: %s", op.Destination)
		}
		if owned, ok := objects[op.Destination]; ok && before.Exists && !sameEvidence(now, plan.ObservedOutput{Exists: true, Object: owned}) {
			return fmt.Errorf("restored ownership changed: %s", op.Destination)
		}
	}
	return nil
}

func stageBackup(backup, stage string, want state.OwnedEntry) error {
	switch want.Kind {
	case "file":
		data, err := readFile(backup)
		if err != nil {
			return err
		}
		return writeNew(stage, data)
	case "copy":
		_, err := skillcopy.Stage(backup, stage)
		return err
	case "link":
		return os.Symlink(want.Target, stage)
	default:
		return fmt.Errorf("unsupported restoration kind %q", want.Kind)
	}
}

func matchesBackup(actual plan.ObservedOutput, want state.OwnedEntry) bool {
	if !actual.Exists || actual.Object.Kind != want.Kind {
		return false
	}
	if want.Kind == "link" {
		return actual.Object.Target == want.Target
	}
	return actual.Object.ContentSHA256 == want.ContentSHA256
}

func rewriteEntries(entries []state.OwnedEntry, updates map[string]plan.ObservedOutput, removed map[string]bool) []state.OwnedEntry {
	result := make([]state.OwnedEntry, 0, len(entries))
	for _, entry := range entries {
		if removed[entry.Destination] {
			continue
		}
		if current, ok := updates[entry.Destination]; ok {
			entry = current.Object
		}
		result = append(result, entry)
	}
	return result
}

func encodeRecord(backup, name string, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return writeRecord(backup, filepath.Join(backup, name), data)
}
