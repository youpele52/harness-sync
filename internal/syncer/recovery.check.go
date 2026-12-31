package syncer

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"harness-sync/internal/plan"
	"harness-sync/internal/securefs"
	"harness-sync/internal/state"
)

func checkPendingReceipt(root *os.Root, data []byte, run *RecoveryRun) error {
	var pointer struct {
		ID, Backup string
		Operations []plan.Intent
	}
	if err := json.Unmarshal(data, &pointer); err != nil || pointer.ID != run.Receipt.ID || pointer.Backup != run.Receipt.Backup || !slices.Equal(pointer.Operations, run.Receipt.Ops) {
		return fmt.Errorf("pending marker differs from receipt; preserve both")
	}
	stored, err := readFile(filepath.Join(run.Receipt.Backup, "changes.json"))
	if err != nil || digest(data) != digest(stored) {
		return fmt.Errorf("pending marker cannot be verified against backup")
	}
	if err := run.prepareInverse(); err != nil {
		return err
	}
	if manifestRestored(root.Name(), *run) {
		if err = checkRestored(root.Name(), *run); err != nil {
			return err
		}
		run.Eligibility = "cleanup"
		run.Reason = "Earlier files are already restored. Clear the marker only."
		return nil
	}
	committed, err := manifestCommitted(root, pointer.ID)
	if err != nil {
		return err
	}
	if committed {
		if err = checkCommitted(root, *run); err != nil {
			return err
		}
		run.Eligibility = "cleanup"
		run.Reason = "Manifest and published outputs verified. Clear the completed marker only."
		return nil
	}
	if run.Receipt.Type == "rollback" {
		return fmt.Errorf("interrupted undo requires manual review; preserve %s", pointer.Backup)
	}
	if run.Outcome == "committed" {
		return fmt.Errorf("committed manifest no longer matches the pending receipt")
	}
	if err = manifestAtPrior(root.Name(), *run); err != nil {
		return err
	}
	if _, err = inversePlan(root.Name(), *run); err != nil {
		return err
	}
	run.Eligibility = "restore"
	run.Reason = "Restore verified changes and preserve backups."
	return nil
}

func checkCommitted(root *os.Root, run RecoveryRun) error {
	m, err := state.ReadManifest(root)
	if err != nil || m == nil || m.Generation != run.Receipt.ID || m.LastTransaction != run.Receipt.ID {
		return fmt.Errorf("cannot verify committed manifest")
	}
	if err = checkGeneration(run.Receipt, *m, false); err != nil {
		return err
	}
	objects := manifestObjects(*m)
	for _, e := range run.Events {
		if e.State == "manifest-postimage" {
			current, err := observe(filepath.Join(root.Name(), "manifest.json"), false)
			if err != nil || e.Observed == nil || !sameEvidence(current, *e.Observed) {
				return fmt.Errorf("committed manifest identity changed")
			}
		}
	}
	for _, op := range run.Receipt.Ops {
		owned, exists := objects[op.Destination]
		now, err := observe(op.Destination, owned.Kind == "copy")
		if err != nil || !sameEvidence(now, plan.ObservedOutput{Exists: exists, Object: owned}) {
			return fmt.Errorf("cannot verify committed output: %s", op.Destination)
		}
		if exists && owned.Kind == "file" {
			if err := checkProfileTarget(op.Destination, op, owned.ContentSHA256); err != nil {
				return err
			}
		}
		if run.Receipt.Type != "rollback" && (op.Action == "remove") == exists {
			return fmt.Errorf("manifest does not account for %s", op.Destination)
		}
	}
	return nil
}

// samePublished compares an output with its recorded stage. The process can be
// killed after the rename but before it records the identity that NTFS changed.
func samePublished(now, stage plan.ObservedOutput) bool {
	if securefs.SameAfterRename(stage.Object.Identity, now.Object.Identity) {
		stage.Object.Identity = now.Object.Identity
	}
	return sameEvidence(now, stage)
}

// A crash can land after exclusive publication but before the success receipt.
// A matching digest alone does not establish that the object came from us.
func verifyInterruptedOutput(run RecoveryRun, index int, now plan.ObservedOutput, last, stage ReceiptEvent) error {
	op, before := run.Receipt.Ops[index], run.Receipt.Before[index]
	if before.Exists {
		if last.State != stateDisplacing && last.State != "displaced" && last.State != "removed" || filepath.Dir(last.Path) != run.Receipt.Backup {
			return fmt.Errorf("missing displacement evidence: %s", op.Destination)
		}
		held, err := observe(last.Path, before.Object.Kind == "copy")
		if err != nil || !sameEvidence(held, before) {
			return fmt.Errorf("quarantined preimage changed for %s", op.Destination)
		}
		if !now.Exists {
			return nil
		}
	}
	if op.Action == "remove" || stage.Observed == nil || !now.Exists || !samePublished(now, *stage.Observed) || filepath.Dir(stage.Path) != filepath.Dir(op.Destination) {
		return fmt.Errorf("ambiguous postimage: %s", op.Destination)
	}
	if _, err := os.Lstat(stage.Path); !os.IsNotExist(err) {
		return fmt.Errorf("original stage still present or inaccessible: %s", stage.Path)
	}
	return nil
}
