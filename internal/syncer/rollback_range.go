package syncer

import (
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sort"

	"harness-sync/internal/plan"
	"harness-sync/internal/securefs"
	"harness-sync/internal/state"
)

// Collapse repeated changes to the same path into one inverse. Intermediate
// generations are verified in memory, never published to the live harness.
type RollbackRange struct {
	RunIDs       []string `json:"run_ids"`
	Destinations []string `json:"destinations"`
	To           string   `json:"to"`
	head         plan.ObservedOutput
	combined     RecoveryRun
}

type priorChange struct {
	op            plan.Intent
	before, after plan.ObservedOutput
	backup        string
	legacy        bool
}

func validGeneration(id string) bool {
	_, err := hex.DecodeString(id)
	return len(id) == 32 && err == nil
}

func manifestObjects(m state.Manifest) map[string]state.OwnedEntry {
	objects := make(map[string]state.OwnedEntry)
	for _, e := range m.Entries {
		objects[e.Destination] = e
	}
	for _, e := range m.Imports {
		objects[e.Output.Destination] = e.Output
	}
	return objects
}

func PlanRollbackRange(dir, to string) (RollbackRange, error) {
	result := RollbackRange{To: to}
	if !validGeneration(to) {
		return result, fmt.Errorf("invalid run ID")
	}
	if err := directory(dir, false); err != nil {
		return result, err
	}
	root, err := securefs.OpenRoot(dir)
	if err != nil {
		return result, err
	}
	defer root.Close()
	if err = securefs.CheckStateRoot(root); err != nil {
		return result, err
	}
	if err = checkPending(root); err != nil {
		return result, err
	}
	result.head, err = observe(filepath.Join(dir, "manifest.json"), false)
	if err != nil {
		return result, err
	}
	m, err := state.ReadManifest(root)
	if err != nil || m == nil {
		return result, fmt.Errorf("cannot establish current ownership generation")
	}
	expected := result.head.Object.ContentSHA256
	changes := map[string]priorChange{}
	var targets []string
	var scopes []receiptScope
	seen := map[string]bool{}
	for {
		id := m.Generation
		if !validGeneration(id) || seen[id] || m.LastTransaction != id {
			return result, fmt.Errorf("broken generation chain")
		}
		seen[id] = true
		run, err := readRecoveryRun(dir, id)
		if err != nil {
			return result, err
		}
		receipt := run.Receipt
		var evidence *ReceiptEvent
		for i := range run.Events {
			e := &run.Events[i]
			if e.State == "manifest-postimage" {
				evidence = e
			}
		}
		if evidence == nil || evidence.Observed == nil || evidence.Observed.Object.ContentSHA256 != expected {
			return result, fmt.Errorf("unverified manifest for run %s", id)
		}
		if len(result.RunIDs) == 0 {
			if !sameEvidence(result.head, *evidence.Observed) {
				return result, fmt.Errorf("manifest replaced since run")
			}
			result.combined.Events = append(result.combined.Events, *evidence)
		}
		expected = receipt.PriorManifestSHA256
		if run.Outcome != "committed" || (receipt.Type != "sync" && receipt.Type != "import") || len(receipt.Before) != len(receipt.Ops) {
			return result, fmt.Errorf("cannot cross incomplete or non-sync run %s", id)
		}
		if err = checkReceiptScope(receipt); err != nil {
			return result, err
		}
		if err = checkGeneration(receipt, *m, false); err != nil {
			return result, err
		}
		if id == to {
			for _, op := range receipt.Ops {
				if newer, ok := changes[op.Destination]; ok && newer.op.Target != op.Target {
					return result, fmt.Errorf("ambiguous target across generations for %s; manual review required", op.Destination)
				}
			}
			break
		}
		result.RunIDs = append(result.RunIDs, id)
		prior, err := readFile(filepath.Join(receipt.Backup, "manifest.json"))
		if err != nil || digest(prior) != receipt.PriorManifestSHA256 {
			return result, fmt.Errorf("run %s has no verified parent manifest", id)
		}
		parent, err := state.ParseManifest(prior)
		if err != nil || parent.Generation != receipt.Parent {
			return result, fmt.Errorf("invalid parent generation for %s", id)
		}
		if err = checkGeneration(receipt, parent, true); err != nil {
			return result, err
		}
		for _, target := range receipt.Targets {
			if !slices.Contains(targets, target) {
				targets = append(targets, target)
			}
		}
		// Older receipts just passed the legacy retirement-root check.
		// Preserve those verified roots in the inverse, too.
		if receipt.Version < cleanupReceiptVersion {
			receipt.Scopes = append(receipt.Scopes, receipt.cleanupScopes()...)
		}
		for _, scope := range receipt.Scopes {
			if !slices.Contains(scopes, scope) {
				scopes = append(scopes, scope)
			}
		}
		beforeObjects, afterObjects := manifestObjects(parent), manifestObjects(*m)
		events := map[string]plan.ObservedOutput{}
		for _, event := range run.Events {
			if event.State == "observed" && event.Observed != nil {
				events[event.OperationID] = *event.Observed
			}
		}
		for i, op := range receipt.Ops {
			path := op.Destination
			before := receipt.Before[i]
			after, ok := events[fmt.Sprintf("%06d", i)]
			if !ok || !filepath.IsAbs(path) || filepath.Clean(path) != path || before.Exists && before.Object.Destination != path || after.Exists && after.Object.Destination != path {
				return result, fmt.Errorf("invalid operation in %s", id)
			}
			if e, owned := afterObjects[path]; owned != after.Exists || owned && !sameEvidence(after, plan.ObservedOutput{Exists: true, Object: e}) {
				return result, fmt.Errorf("postimage outside generation: %s", path)
			}
			if before.Exists {
				if e, owned := beforeObjects[path]; !owned || !sameEvidence(before, plan.ObservedOutput{Exists: true, Object: e}) {
					return result, fmt.Errorf("cannot verify prior ownership of %s", path)
				}
			}
			backup := filepath.Join(receipt.Backup, fmt.Sprintf("item-%06d", i))
			if before.Exists {
				if err := verifyRecoveryBackup(backup, before.Object); err != nil {
					return result, err
				}
			}
			change, exists := changes[path]
			if !exists {
				current, err := observe(path, op.Kind == "copy")
				if err != nil || !sameEvidence(after, current) {
					return result, fmt.Errorf("changed since sync: %s", path)
				}
				if current.Exists && current.Object.Kind == "file" {
					if err := checkProfileTarget(path, op, current.Object.ContentSHA256); err != nil {
						return result, err
					}
				}
				change = priorChange{op: op, after: after, legacy: receipt.Version == 1}
			} else if change.op.Target != op.Target || change.op.Kind != op.Kind {
				return result, fmt.Errorf("ambiguous target across generations for %s; manual review required", path)
			} else if !sameEvidence(change.before, after) {
				return result, fmt.Errorf("discontinuous path: %s", path)
			}
			change.before = before
			change.backup = backup
			changes[path] = change
		}
		result.combined.Receipt = receipt
		m = &parent
	}
	if len(result.RunIDs) == 0 {
		return result, nil
	}
	r := &result.combined
	r.Receipt.Ops = nil
	r.Receipt.Before = nil
	r.Receipt.ID = result.RunIDs[0]
	r.Receipt.Targets, r.Receipt.Scopes = targets, scopes
	if len(scopes) != 0 {
		r.Receipt.Version = receiptVersion
	}
	r.preimages = map[int]string{}
	for path := range changes {
		result.Destinations = append(result.Destinations, path)
	}
	sort.Strings(result.Destinations)
	for i, path := range result.Destinations {
		c := changes[path]
		if state.Retired(c.op.Target) && !slices.Contains(targets, c.op.Target) {
			r.Receipt.Version = cleanupReceiptVersion
		}
		// A mixed range must carry forward the same scope that bound
		// this v1 operation during validation.
		if c.legacy && r.Receipt.Version >= receiptVersion && slices.Contains(targets, c.op.Target) {
			scope := legacyScope(c.op)
			if !slices.Contains(r.Receipt.Scopes, scope) {
				r.Receipt.Scopes = append(r.Receipt.Scopes, scope)
			}
		}
		r.Receipt.Ops = append(r.Receipt.Ops, c.op)
		r.Receipt.Before = append(r.Receipt.Before, c.before)
		r.preimages[i] = c.backup
		r.Events = append(r.Events, ReceiptEvent{State: "observed", OperationID: fmt.Sprintf("%06d", i), Path: path, Observed: &c.after})
	}
	r.guards, err = guardInverse(r.Receipt.Ops)
	return result, err
}

func ApplyRollbackRange(dir string, reviewed RollbackRange) error {
	return withLock(dir, func(root *os.Root, lock *state.MutationLock) error {
		if watchActive(dir) {
			return fmt.Errorf("stop watch before rollback")
		}
		current, err := PlanRollbackRange(dir, reviewed.To)
		if err != nil {
			return err
		}
		if !reflect.DeepEqual(current, reviewed) {
			return fmt.Errorf("rollback range changed; review again")
		}
		if len(current.RunIDs) == 0 {
			return nil
		}
		return undoAndRecord(dir, root, lock, current.combined)
	})
}

func (r RecoveryRun) preimage(i int) string {
	if path, ok := r.preimages[i]; ok {
		return path
	}
	return filepath.Join(r.Receipt.Backup, fmt.Sprintf("item-%06d", i))
}
