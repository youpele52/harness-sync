package syncer

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"harness-sync/internal/plan"
	"harness-sync/internal/securefs"
	"harness-sync/internal/skillcopy"
	"harness-sync/internal/state"
)

var recoveryIntervene = func(string, string) error { return nil }

type inverseAction struct {
	Index    int
	Intent   plan.Intent
	Before   plan.ObservedOutput
	After    plan.ObservedOutput
	Active   bool
	Done     bool
	Restored plan.ObservedOutput
}

func inversePlan(stateDir string, run RecoveryRun) ([]inverseAction, error) {
	if err := verifyPriorManifest(stateDir, run); err != nil {
		return nil, err
	}
	if len(run.Receipt.Ops) != len(run.Receipt.Before) {
		return nil, fmt.Errorf("receipt preimages do not match operations")
	}
	actions := make([]inverseAction, len(run.Receipt.Ops))
	latest := make(map[int]ReceiptEvent)
	staged := make(map[int]ReceiptEvent)
	progress := make([]restoreProgress, len(actions))
	for _, event := range run.Events {
		var i int
		if _, err := fmt.Sscanf(event.OperationID, "%06d", &i); err != nil || i < 0 || i >= len(actions) {
			continue
		}
		if event.State == "staged" {
			staged[i] = event
		}
		if event.State == "renamed" && staged[i].Path == event.Path && staged[i].Observed != nil && event.Observed != nil {
			original := *staged[i].Observed
			original.Object.Identity = event.Observed.Object.Identity
			if sameEvidence(original, *event.Observed) {
				staged[i] = event
			}
		}
		progress[i].add(event)
		if event.State == stateDisplacing || event.State == "observed" || event.State == "removed" || event.State == "displaced" {
			latest[i] = event
		}
	}
	for i, op := range run.Receipt.Ops {
		before := run.Receipt.Before[i]
		a := inverseAction{Index: i, Intent: op, Before: before}
		if !filepath.IsAbs(op.Destination) || filepath.Clean(op.Destination) != op.Destination {
			return nil, fmt.Errorf("unsafe destination in receipt")
		}
		now, err := observe(op.Destination, op.Kind == "copy")
		if err != nil {
			return nil, err
		}
		if sameEvidence(now, before) {
			actions[i] = a
			continue
		}
		if restored, ok := progress[i].done(op, before); ok {
			a.After, a.Restored, a.Active, a.Done = restored, restored, true, true
			actions[i] = a
			continue
		}
		event := latest[i]
		if progress[i].removed(run, op, now) {
			event.Observed = &now
		} else if event.State == stateDisplacing || event.State == "displaced" || event.State == "removed" || event.State == "" {
			if err := verifyInterruptedOutput(run, i, now, event, staged[i]); err != nil {
				return nil, err
			}
			event.Observed = &now
		} else if event.Observed == nil || !sameEvidence(now, *event.Observed) {
			return nil, fmt.Errorf("destination changed since run: %s", op.Destination)
		}
		if before.Exists && !validPriorKind(before.Object.Kind) {
			return nil, fmt.Errorf("unsupported prior object kind at %s", op.Destination)
		}
		if op.Kind != "file" && op.Kind != "link" && op.Kind != "copy" {
			return nil, fmt.Errorf("unsupported output kind %q", op.Kind)
		}
		if before.Exists {
			backup := run.preimage(i)
			if err = verifyRecoveryBackup(backup, before.Object); err != nil {
				return nil, err
			}
		}
		a.After, a.Active = *event.Observed, true
		actions[i] = a
	}
	return actions, nil
}

func verifyPriorManifest(stateDir string, run RecoveryRun) error {
	backup := filepath.Join(run.Receipt.Backup, "manifest.json")
	if run.Receipt.PriorManifestSHA256 == "" {
		if run.Receipt.Parent != "absent" {
			return fmt.Errorf("receipt lacks required prior manifest evidence")
		}
		if _, err := os.Lstat(backup); err == nil {
			return fmt.Errorf("unexpected prior manifest backup")
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		root, err := securefs.OpenRoot(stateDir)
		if err != nil {
			return err
		}
		defer root.Close()
		manifest, err := state.ReadManifest(root)
		if err != nil {
			return err
		}
		if manifest == nil {
			if run.Outcome == "committed" {
				return fmt.Errorf("committed run manifest is missing")
			}
			return nil
		}
		if manifest.Generation != run.Receipt.ID {
			return fmt.Errorf("manifest generation changed since run")
		}
		for _, event := range run.Events {
			if event.State == "manifest-postimage" && event.Observed != nil {
				current, err := observe(filepath.Join(stateDir, "manifest.json"), false)
				if err != nil || !sameEvidence(current, *event.Observed) {
					return fmt.Errorf("manifest identity changed since run")
				}
				return nil
			}
		}
		return fmt.Errorf("run lacks verified post-manifest identity")
	}
	data, err := readFile(backup)
	if err != nil || digest(data) != run.Receipt.PriorManifestSHA256 {
		return fmt.Errorf("prior manifest backup is missing or corrupt")
	}
	prior, err := state.ParseManifest(data)
	if err != nil {
		return err
	}
	if prior.Generation != run.Receipt.Parent {
		return fmt.Errorf("prior manifest generation does not match receipt")
	}
	root, err := securefs.OpenRoot(stateDir)
	if err != nil {
		return err
	}
	defer root.Close()
	live, err := state.ReadManifest(root)
	if err != nil {
		return err
	}
	if live == nil {
		if run.Outcome == "committed" {
			return fmt.Errorf("committed run manifest is missing")
		}
		return nil
	}
	liveData, err := readFile(filepath.Join(stateDir, "manifest.json"))
	if err != nil {
		return err
	}
	if digest(liveData) == run.Receipt.PriorManifestSHA256 {
		return nil
	}
	if live.Generation != run.Receipt.ID {
		return fmt.Errorf("manifest generation changed since run")
	}
	for _, event := range run.Events {
		if event.State == "manifest-postimage" && event.Observed != nil {
			current, err := observe(filepath.Join(stateDir, "manifest.json"), false)
			if err != nil || !sameEvidence(current, *event.Observed) {
				return fmt.Errorf("manifest identity changed since run")
			}
			return nil
		}
	}
	return fmt.Errorf("run lacks verified post-manifest identity")
}

func validPriorKind(kind string) bool { return kind == "file" || kind == "copy" || kind == "link" }

func verifyRecoveryBackup(path string, want state.OwnedEntry) error {
	switch want.Kind {
	case "file":
		data, err := readFile(path)
		if err != nil || digest(data) != want.ContentSHA256 {
			return fmt.Errorf("corrupt or missing backup for %s", want.Destination)
		}
	case "copy":
		hash, err := skillcopy.Digest(path)
		if err != nil || hash != want.ContentSHA256 {
			return fmt.Errorf("corrupt or missing tree backup for %s", want.Destination)
		}
	case "link":
		data, err := readFile(path)
		if err != nil || string(data) != want.Target {
			return fmt.Errorf("corrupt or missing link backup for %s", want.Destination)
		}
	default:
		return fmt.Errorf("unsupported backup kind %q", want.Kind)
	}
	return nil
}

func (r RunReceipt) BackupRoot() string { return filepath.Dir(filepath.Dir(r.Backup)) }

func applyInverseAction(run RecoveryRun, action *inverseAction) error {
	if action.Done {
		return nil
	}
	path := action.Intent.Destination
	dir := filepath.Dir(path)
	if err := directory(dir, false); err != nil {
		return err
	}
	now, err := observe(path, action.Intent.Kind == "copy")
	if err != nil || !sameEvidence(now, action.After) {
		return fmt.Errorf("destination changed before inverse: %s", path)
	}
	quarantine := ""
	if now.Exists {
		if err = recoveryIntervene("before-displacement", path); err != nil {
			return err
		}
		quarantine = filepath.Join(run.Receipt.Backup, ".hs-recovery-"+token())
		if err = recordRestoreStep(run, action.Index, stateWithdrawing, quarantine, action.After); err != nil {
			return err
		}
		if err = exclusive(path, quarantine); err != nil {
			return fmt.Errorf("cannot exclusively quarantine %s: %w", path, err)
		}
		moved, moveErr := observe(quarantine, action.Intent.Kind == "copy")
		if moveErr != nil || !sameEvidence(moved, action.After) {
			return fmt.Errorf("displaced object differs from verified postimage; preserve %s", quarantine)
		}
		if err = syncDir(run.Receipt.Backup); err != nil {
			return err
		}
		if err = recoveryIntervene("after-displacement", path); err != nil {
			return fmt.Errorf("preserve displaced object %s: %w", quarantine, err)
		}
	}
	if !action.Before.Exists {
		return syncDir(dir)
	}
	backup := run.preimage(action.Index)
	stage := filepath.Join(dir, ".hs-restore-"+token())
	if err = stageBackup(backup, stage, action.Before.Object); err != nil {
		return err
	}
	staged, err := observe(stage, action.Before.Object.Kind == "copy")
	if err != nil {
		return err
	}
	if !matchesBackup(staged, action.Before.Object) {
		return fmt.Errorf("restoration stage differs from backup: %s", stage)
	}
	publishedID, release, err := pinStage(stage, staged.Object.Identity, action.Before.Object.Kind == "copy")
	if err != nil {
		return err
	}
	defer release()
	staged.Object.Identity, err = publishedID()
	if err != nil {
		return err
	}
	if err = recordRestoreStep(run, action.Index, stateRestoring, stage, staged); err != nil {
		return err
	}
	if err = recoveryIntervene("before-publication", path); err != nil {
		return err
	}
	if err = exclusive(stage, path); err != nil {
		var restore error
		if quarantine != "" {
			restore = exclusive(quarantine, path)
		}
		return fmt.Errorf("restore publication failed: %w; postimage quarantine restore: %v", err, restore)
	}
	actual, err := observe(path, action.Before.Object.Kind == "copy")
	if err == nil {
		staged.Object.Identity, err = publishedID()
	}
	staged.Object.Destination = path
	if err != nil || !sameEvidence(actual, staged) {
		return fmt.Errorf("restored identity verification failed: %s", path)
	}
	action.Restored = actual
	return syncDir(dir)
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

func rebuiltManifest(run RecoveryRun, actions []inverseAction, transaction string) ([]byte, error) {
	path := filepath.Join(run.Receipt.Backup, "manifest.json")
	data, err := readFile(path)
	if errors.Is(err, os.ErrNotExist) && run.Receipt.PriorManifestSHA256 == "" {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if run.Receipt.PriorManifestSHA256 == "" || digest(data) != run.Receipt.PriorManifestSHA256 {
		return nil, fmt.Errorf("prior manifest backup does not match receipt")
	}
	manifest, err := state.ParseManifest(data)
	if err != nil {
		return nil, err
	}
	updates := map[string]plan.ObservedOutput{}
	removed := map[string]bool{}
	for _, a := range actions {
		if !a.Active {
			continue
		}
		current := a.Restored
		if current.Exists {
			updates[a.Intent.Destination] = current
		} else {
			removed[a.Intent.Destination] = true
		}
	}
	manifest.Entries = rewriteEntries(manifest.Entries, updates, removed)
	imports := make([]state.ImportRecord, 0, len(manifest.Imports))
	for _, record := range manifest.Imports {
		dest := record.Output.Destination
		if removed[dest] {
			continue
		}
		if current, ok := updates[dest]; ok {
			record.Output = current.Object
		}
		imports = append(imports, record)
	}
	manifest.Imports = imports
	manifest.Generation, manifest.LastTransaction = transaction, transaction
	encoded, err := json.Marshal(manifest)
	if err != nil {
		return nil, err
	}
	if _, err = state.ParseManifest(encoded); err != nil {
		return nil, err
	}
	return encoded, nil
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
