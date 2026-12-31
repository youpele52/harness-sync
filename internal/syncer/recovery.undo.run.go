package syncer

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"

	"harness-sync/internal/plan"
	"harness-sync/internal/securefs"
	"harness-sync/internal/skillcopy"
	"harness-sync/internal/state"
)

func undoAndRecord(stateDir string, root *os.Root, lock *state.MutationLock, run RecoveryRun) error {
	// The complete inverse plan is validated before the first output mutation.
	actions, err := inversePlan(stateDir, run)
	if err != nil {
		return err
	}
	id := token()
	backupDir := filepath.Join(stateDir, "backups", id)
	if err = securefs.MkdirPrivate(backupDir); err != nil {
		return err
	}
	if err = backupCurrent(run, actions, backupDir); err != nil {
		return err
	}
	if err = recordManualReceipt(run, actions, id, backupDir, stateDir); err != nil {
		return err
	}
	marker := filepath.Join(stateDir, "sync-pending.json")
	markerData, _ := json.Marshal(struct {
		ID, Backup string
		Operations []plan.Intent
	}{id, backupDir, inverseIntents(actions)})
	if err = writeNew(filepath.Join(backupDir, "changes.json"), markerData); err != nil {
		return err
	}
	if err = writeState(marker, markerData, plan.ObservedOutput{}); err != nil {
		return err
	}
	for i := len(actions) - 1; i >= 0; i-- {
		if actions[i].Active {
			if err = lock.Revalidate(root); err != nil {
				return err
			}
			if err = applyInverseAction(run, &actions[i]); err != nil {
				return err
			}
		}
	}
	if err = lock.Revalidate(root); err != nil {
		return err
	}
	if err = restorePriorManifest(stateDir, run, actions, id); err != nil {
		return err
	}
	if err = recordReceiptEvent(stateDir, id, ReceiptEvent{State: "outcome", Detail: "committed"}); err != nil {
		return err
	}
	return clearPending(stateDir, marker, markerData, id)
}

func inverseIntents(actions []inverseAction) []plan.Intent {
	var intents []plan.Intent
	for _, action := range actions {
		if action.Active {
			intents = append(intents, action.Intent)
		}
	}
	return intents
}

func backupCurrent(run RecoveryRun, actions []inverseAction, dir string) error {
	manifest, err := readFile(filepath.Join(run.Receipt.BackupRoot(), "manifest.json"))
	if err == nil {
		if err = writeNew(filepath.Join(dir, "manifest.json"), manifest); err != nil {
			return err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	for i, action := range actions {
		if !action.Active {
			continue
		}
		current, err := observe(action.Intent.Destination, action.Intent.Kind == "copy")
		if err != nil {
			return err
		}
		out := filepath.Join(dir, fmt.Sprintf("item-%06d", i))
		if current.Exists {
			switch current.Object.Kind {
			case "file":
				data, e := readFile(action.Intent.Destination)
				if e != nil {
					return e
				}
				err = writeNew(out, data)
			case "copy":
				_, err = skillcopy.Stage(action.Intent.Destination, out)
			case "link":
				err = writeNew(out, []byte(current.Object.Target))
			default:
				return fmt.Errorf("unsupported current backup kind")
			}
			if err != nil {
				return err
			}
		}
	}
	return syncDir(dir)
}

func recordManualReceipt(prior RecoveryRun, actions []inverseAction, id, backupDir, stateDir string) error {
	before := make([]plan.ObservedOutput, 0, len(actions))
	ops := make([]plan.Intent, 0, len(actions))
	for _, action := range actions {
		if action.Active {
			before = append(before, action.After)
			ops = append(ops, action.Intent)
		}
	}
	r := RunReceipt{Version: prior.Receipt.Version, ID: id, Type: "rollback", Created: nowUTC(), Source: prior.Receipt.Source, Targets: prior.Receipt.Targets, Scopes: prior.Receipt.Scopes, Parent: prior.Receipt.Parent, ParentRunID: prior.Receipt.ID, Backup: backupDir, Ops: ops, Before: before}
	// A new undo of a legacy prune must also survive a home change
	// between committing its manifest and clearing the pending marker.
	if r.Version < cleanupReceiptVersion {
		if cleanup := r.cleanupScopes(); len(cleanup) != 0 {
			if r.Version == 1 {
				r.Scopes = nil
				for _, op := range ops {
					if scope := legacyScope(op); slices.Contains(r.Targets, op.Target) && !slices.Contains(r.Scopes, scope) {
						r.Scopes = append(r.Scopes, scope)
					}
				}
			}
			r.Scopes = append(r.Scopes, cleanup...)
			r.Version = cleanupReceiptVersion
		}
	}
	if err := encodeRecord(backupDir, "receipt.json", r); err != nil {
		return err
	}
	if err := directory(filepath.Join(backupDir, "events"), true); err != nil {
		return err
	}
	return recordReceiptEvent(stateDir, id, ReceiptEvent{State: "prepared", Detail: "manual rollback backup verified"})
}

func recoverPendingRun(stateDir string, root *os.Root, lock *state.MutationLock, run RecoveryRun) error {
	return finishRecovery(stateDir, root, lock, run, run.Receipt.ID)
}

func clearPendingForRun(stateDir string, run *RecoveryRun) error {
	data, err := readFile(filepath.Join(stateDir, "sync-pending.json"))
	if err != nil {
		return err
	}
	return clearPending(stateDir, filepath.Join(stateDir, "sync-pending.json"), data, run.Receipt.ID)
}

func clearPending(stateDir, marker string, data []byte, id string) error {
	current, err := readFile(marker)
	if err != nil || digest(current) != digest(data) {
		return fmt.Errorf("pending marker changed; preserve it")
	}
	archive := filepath.Join(stateDir, "backups", id, "pending-complete.json")
	if err = exclusive(marker, archive); err != nil {
		return err
	}
	archived, err := readFile(archive)
	if err != nil || digest(archived) != digest(data) {
		restore := exclusive(archive, marker)
		return fmt.Errorf("pending marker archive changed; restore: %v", restore)
	}
	if err = syncDir(stateDir); err != nil {
		return err
	}
	return syncDir(filepath.Dir(archive))
}

func finishRecovery(stateDir string, root *os.Root, lock *state.MutationLock, run RecoveryRun, receiptID string) error {
	run.pending = true
	if err := manifestAtPrior(stateDir, run); err != nil {
		return err
	}
	actions, err := inversePlan(stateDir, run)
	if err != nil {
		return err
	}
	for i := len(actions) - 1; i >= 0; i-- {
		if actions[i].Active {
			if err = lock.Revalidate(root); err != nil {
				return err
			}
			if err = applyInverseAction(run, &actions[i]); err != nil {
				return err
			}
		}
	}
	if err = lock.Revalidate(root); err != nil {
		return err
	}
	if err = restorePriorManifest(stateDir, run, actions, receiptID); err != nil {
		return err
	}
	return finishRestored(stateDir, receiptID)
}

func finishRestored(stateDir, id string) error {
	if err := recordReceiptEvent(stateDir, id, ReceiptEvent{State: "outcome", Detail: "rolled_back"}); err != nil {
		return err
	}
	return clearPendingForRun(stateDir, &RecoveryRun{Receipt: RunReceipt{ID: id}})
}

func (b *batch) compensateApplyFailure(id, marker string, markerData []byte, root *os.Root, lock *state.MutationLock) error {
	stateDir := b.Input.State
	if err := b.verifyKiro(); err != nil {
		return err
	}
	run, err := readRecoveryRun(stateDir, id)
	if err != nil {
		return err
	}
	if err = run.prepareInverse(); err != nil {
		return err
	}
	run.pending = true
	if err := manifestAtPrior(stateDir, run); err != nil {
		return err
	}
	actions, err := inversePlan(stateDir, run)
	if err != nil {
		return err
	}
	for i := len(actions) - 1; i >= 0; i-- {
		if !actions[i].Active {
			continue
		}
		if err = lock.Revalidate(root); err != nil {
			return err
		}
		if err = applyInverseAction(run, &actions[i]); err != nil {
			return err
		}
	}
	if err = lock.Revalidate(root); err != nil {
		return err
	}
	if err = restorePriorManifest(stateDir, run, actions, token()); err != nil {
		return err
	}
	if err = recordReceiptEvent(stateDir, id, ReceiptEvent{State: "outcome", Detail: "rolled_back"}); err != nil {
		return err
	}
	return clearPending(stateDir, marker, markerData, id)
}

func nowUTC() time.Time { return time.Now().UTC() }

func manifestCommitted(root *os.Root, id string) (bool, error) {
	manifest, err := state.ReadManifest(root)
	if err != nil {
		return false, err
	}
	return manifest != nil && manifest.Generation == id && manifest.LastTransaction == id, nil
}

func manifestAtPrior(stateDir string, run RecoveryRun) error {
	path := filepath.Join(stateDir, "manifest.json")
	if run.Receipt.PriorManifestSHA256 == "" {
		if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
			return nil
		} else if err != nil {
			return err
		}
		return fmt.Errorf("manifest appeared after a run with no prior manifest")
	}
	data, err := readFile(path)
	if err != nil || digest(data) != run.Receipt.PriorManifestSHA256 {
		return fmt.Errorf("manifest is not the verified pre-run generation")
	}
	return nil
}

func restorePriorManifest(stateDir string, run RecoveryRun, actions []inverseAction, transaction string) error {
	if err := run.guards.verify(); err != nil {
		return err
	}
	if err := verifyPriorManifest(stateDir, run); err != nil {
		return err
	}
	for _, a := range actions {
		expected := a.Before
		if a.Active {
			expected = a.Restored
		}
		actual, err := observe(a.Intent.Destination, expected.Object.Kind == "copy")
		if err != nil || !sameEvidence(expected, actual) {
			return fmt.Errorf("restored destination changed before ownership commit: %s", a.Intent.Destination)
		}
	}
	data, err := rebuiltManifest(run, actions, transaction)
	if err != nil {
		return err
	}
	path := filepath.Join(stateDir, "manifest.json")
	if data != nil {
		prior, err := observe(path, false)
		if err != nil {
			return err
		}
		if run.pending {
			if err = recordReceiptEvent(stateDir, run.Receipt.ID, ReceiptEvent{State: stateManifestRestoring, Path: path, Detail: digest(data)}); err != nil {
				return err
			}
		}
		if err = writeState(path, data, prior); err != nil {
			return err
		}
		return run.guards.verify()
	}
	current, err := observe(path, false)
	if err != nil {
		return err
	}
	if !current.Exists {
		return nil
	}
	if current.Object.Kind != "file" {
		return fmt.Errorf("unexpected manifest object; preserve %s", path)
	}
	root, err := securefs.OpenRoot(stateDir)
	if err != nil {
		return err
	}
	manifest, err := state.ReadManifest(root)
	root.Close()
	if err != nil || manifest == nil || manifest.Generation != run.Receipt.ID {
		return fmt.Errorf("manifest changed after first run; preserve %s", path)
	}
	for _, event := range run.Events {
		if event.State == "manifest-postimage" && event.Observed != nil && sameEvidence(current, *event.Observed) {
			quarantine := filepath.Join(stateDir, ".hs-previous-"+token())
			if err = exclusive(path, quarantine); err != nil {
				return err
			}
			moved, err := observe(quarantine, false)
			if err != nil || !sameEvidence(moved, current) {
				return fmt.Errorf("manifest displaced ambiguously; preserve %s", quarantine)
			}
			if err = syncDir(stateDir); err != nil {
				return err
			}
			if err = run.guards.verify(); err != nil {
				return err
			}
			return recordReceiptEvent(stateDir, run.Receipt.ID, ReceiptEvent{State: "manifest-displaced", Path: quarantine, Observed: &moved})
		}
	}
	return fmt.Errorf("manifest lacks verified postimage identity")
}
