package syncer

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"

	"harness-sync/internal/jsoncheck"
	"harness-sync/internal/plan"
	"harness-sync/internal/state"
)

// A copied tree has no target marker. Resolve only copies about to be changed,
// walking the active generation chain once, not the entire backup directory.
// This includes removals planned separately for renamed and retired skills.
func (b *batch) checkCopyTargets() {
	if b.ImportInto != "" { // importGroup already checks ImportRecord.Into
		return
	}
	pending := map[string]string{}
	for _, op := range b.report.Operations {
		if op.Precondition.Kind == "copy" {
			pending[op.Destination] = op.Precondition.ContentSHA256
		}
	}
	if len(pending) == 0 {
		return
	}
	owners := make(map[string]string, len(pending))
	b.copyEvidence = map[string]string{}
	for id := b.manifest.Generation; len(pending) != 0 && validGeneration(id); {
		dir := filepath.Join(b.Input.State, "backups", id)
		path := filepath.Join(dir, "receipt.json")
		if b.copyEvidence[path] != "" || directory(dir, false) != nil {
			break
		}
		var r RunReceipt
		if !b.copyRecord(path, &r) || r.ID != id || r.Backup != dir || r.Version < 1 || r.Version > cleanupReceiptVersion {
			break
		}
		// Check the independent operation record without running inverse
		// planning or opening unrelated profiles and per-operation events.
		var changes struct {
			ID, Backup string
			Operations []plan.Intent
		}
		if !b.copyRecord(filepath.Join(dir, "changes.json"), &changes) || changes.ID != id || changes.Backup != dir || !slices.Equal(changes.Operations, r.Ops) {
			break
		}
		id = r.Parent
		if r.Type == "rollback" {
			// Parent is the generation restored, including for range undo.
			continue
		}
		if r.Type != "sync" && r.Type != "import" {
			break
		}
		seen := make(map[string]bool, len(r.Ops))
		for _, op := range r.Ops {
			if seen[op.Destination] {
				delete(owners, op.Destination)
				delete(pending, op.Destination)
				continue
			}
			seen[op.Destination] = true
			hash, needed := pending[op.Destination]
			if !needed {
				continue
			}
			// Automatic recovery can restore the preimage under this
			// transaction's ID. In that case consult the prior writer.
			if op.Precondition.Kind == "copy" && op.Precondition.ContentSHA256 == hash {
				continue
			}
			delete(pending, op.Destination)
			if r.Type == "sync" && op.Kind == "copy" && (op.Action == "create" || op.Action == "update") && op.Value == hash && r.binds(op) {
				owners[op.Destination] = op.Target
			}
		}
		if len(pending) != 0 {
			// A receipt alone must not be able to skip a newer writer.
			parent := filepath.Join(dir, "manifest.json")
			data, err := readFile(parent)
			if err != nil || digest(data) != r.PriorManifestSHA256 {
				break
			}
			m, err := state.ParseManifest(data)
			if err != nil || m.Generation != id || m.LastTransaction != id {
				break
			}
			b.copyEvidence[parent] = r.PriorManifestSHA256
		}
	}
	b.report.Operations = slices.DeleteFunc(b.report.Operations, func(op plan.Intent) bool {
		if op.Precondition.Kind != "copy" || owners[op.Destination] == op.Target {
			return false
		}
		reason := "cannot verify the target of this copied skill; check the original sync backup"
		if owner := owners[op.Destination]; owner != "" {
			reason = "skill copied for " + owner + ", not " + op.Target + "; choose a separate target root"
		}
		if state.Retired(op.Target) {
			b.report.Warnings = append(b.report.Warnings, "kept "+op.Destination+": "+reason)
		} else {
			b.report.Conflicts = append(b.report.Conflicts, plan.IntentConflict{Target: op.Target, Destination: op.Destination, Reason: reason})
		}
		return true
	})
}

func (b *batch) copyRecord(path string, record any) bool {
	data, err := readFile(path)
	if err != nil || jsoncheck.Validate(data) != nil || json.Unmarshal(data, record) != nil {
		return false
	}
	b.copyEvidence[path] = digest(data)
	return true
}

func (b *batch) verifyCopyEvidence() error {
	for path, hash := range b.copyEvidence {
		if err := directory(filepath.Dir(path), false); err != nil {
			return err
		}
		data, err := readFile(path)
		if err != nil || digest(data) != hash {
			return fmt.Errorf("copied skill target evidence changed; retry sync")
		}
	}
	return nil
}
