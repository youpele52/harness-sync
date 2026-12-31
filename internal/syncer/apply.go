package syncer

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"

	"harness-sync/internal/bootstrap"
	"harness-sync/internal/plan"
	"harness-sync/internal/securefs"
	"harness-sync/internal/skillcopy"
	"harness-sync/internal/state"
)

var ErrCanceled = errors.New("sync canceled")

// Run uses the same planner for all three modes. No state is created for
// read-only commands, preflight conflicts or an unchanged repeat run.
func Run(o Options) Report {
	r := Report{Version: 1, Source: o.Input.Source, Mode: "sync", Status: "error", Operations: []plan.Intent{}, Errors: []string{}, Warnings: []string{}, Conflicts: []plan.IntentConflict{}, Stale: []string{}, Completed: []string{}}
	for _, t := range o.Input.Targets {
		r.Targets = append(r.Targets, t.Name)
	}
	sort.Strings(r.Targets)
	if o.Input.Status {
		r.Mode = "status"
		o.Input.Prune = false
	} else if o.DryRun {
		r.Mode = "dry-run"
	}
	if o.ImportInto != "" {
		r.Mode = "import"
		if o.DryRun {
			r.Mode = "import-preview"
		}
	}
	if err := run(o, &r); err != nil {
		r.FailureCode, r.Failure = assistCause(err), err
		r.Errors = append(r.Errors, err.Error())
		if r.Exit == 0 {
			r.Exit = 3
		}
		if r.Backup != "" && r.Status != "bootstrap_failed" && r.Status != "rolled_back" && r.Status != "recovery_required" {
			r.Status = "recovery_required"
		}
	}
	return r
}

func run(o Options, r *Report) error {
	if o.Workers < 1 || o.Workers > 8 {
		return fmt.Errorf("workers must be between 1 and 8")
	}
	b, err := prepare(o, r)
	if err != nil {
		return err
	}
	if len(r.Conflicts) > 0 {
		r.Status = "conflict"
		r.Exit = 3
		return nil
	}
	changed := len(r.Operations) > 0 || b.dirty || o.Bootstrap
	if o.Bootstrap {
		r.Warnings = append(r.Warnings, "Pi bootstrap requested; package installation runs only on apply")
	}
	if o.Confirm != nil && !o.Input.Status && !o.DryRun {
		if err := o.Confirm(*r); err != nil {
			if errors.Is(err, ErrCanceled) {
				r.Status = "canceled"
				r.Exit = 130
				return nil
			}
			return err
		}
	}
	if o.Input.Status || o.DryRun || !changed {
		r.Status = "clean"
		if len(r.Stale) > 0 || o.Input.Prune && len(r.Kept) > 0 {
			r.Status = "stale"
		}
		if changed {
			r.Status = "planned"
		}
		if o.Input.Status && (changed || len(r.Stale) > 0) {
			r.Status = "drift"
			r.Exit = 3
		}
		return nil
	}
	return withLock(o.Input.State, func(root *os.Root, lock *state.MutationLock) error {
		// A competing sync may have finished while we acquired the state lock.
		current, err := observe(filepath.Join(o.Input.State, "manifest.json"), false)
		if err != nil || current != b.prior {
			return fmt.Errorf("manifest changed; retry sync")
		}
		if err = b.verify(b.observed); err != nil {
			return err
		}
		if err = b.verifyLegacyReport(); err != nil {
			return err
		}
		id := token()
		backup := filepath.Join(o.Input.State, "backups", id)
		if err = directory(filepath.Dir(backup), true); err != nil {
			return err
		}
		if err = securefs.MkdirPrivate(backup); err != nil {
			return err
		}
		r.Backup = backup
		if err = b.backup(); err != nil {
			return err
		}
		if err = beginReceipt(b, id); err != nil {
			return err
		}
		if err = recordReceiptEvent(o.Input.State, id, ReceiptEvent{State: "prepared", Detail: "preimages and backup verified"}); err != nil {
			return err
		}
		marker := filepath.Join(o.Input.State, "sync-pending.json")
		data, err := json.Marshal(struct {
			ID, Backup string
			Operations []plan.Intent
		}{id, backup, r.Operations})
		if err != nil {
			return err
		}
		if err = writeNew(filepath.Join(backup, "changes.json"), data); err != nil {
			return err
		}
		if err = writeState(marker, data, plan.ObservedOutput{}); err != nil {
			return err
		}
		if o.Bootstrap {
			if err = directory(b.piRoot, true); err != nil {
				return err
			}
			msg, e := bootstrap.Pi(b.piRoot, backup)
			if msg != "" {
				r.Warnings = append(r.Warnings, msg)
			}
			if e != nil {
				r.Status = "bootstrap_failed"
				r.Exit = 4
				return e
			}
			if err = b.verify(b.observed); err != nil {
				return err
			}
		}
		if err = b.execute(root, lock); err != nil {
			original := err
			if recoveryErr := compensateApplyFailure(o.Input.State, id, marker, data, root, lock); recoveryErr == nil {
				r.Status = "rolled_back"
				r.Exit = 3
				return fmt.Errorf("apply failed and was rolled back; original error: %w", original)
			} else {
				_ = recordReceiptEvent(o.Input.State, id, ReceiptEvent{State: "outcome", Path: marker, Detail: "recovery_required: " + recoveryErr.Error()})
				return fmt.Errorf("apply failed; recovery_required: %v; original error: %w", recoveryErr, original)
			}
		}
		if err = b.commit(root, lock, id); err != nil {
			committed, checkErr := manifestCommitted(root, id)
			if checkErr == nil && committed {
				if recordErr := recordManifestPostimage(o.Input.State, id); recordErr != nil {
					return fmt.Errorf("manifest committed but identity evidence failed; recovery_required: %w", recordErr)
				}
				if recordErr := recordReceiptEvent(o.Input.State, id, ReceiptEvent{State: "outcome", Detail: "committed"}); recordErr != nil {
					return fmt.Errorf("manifest committed but receipt finalization failed; recovery_required: %w", recordErr)
				}
				if clearErr := clearPending(o.Input.State, marker, data, id); clearErr != nil {
					return fmt.Errorf("manifest committed; recovery_required during pending cleanup: %w", clearErr)
				}
				r.Status = "synced"
				return nil
			}
			original := err
			if checkErr != nil {
				original = errors.Join(original, checkErr)
			}
			if recoveryErr := compensateApplyFailure(o.Input.State, id, marker, data, root, lock); recoveryErr == nil {
				r.Status = "rolled_back"
				r.Exit = 3
				return fmt.Errorf("manifest publication failed and was rolled back; original error: %w", original)
			} else {
				_ = recordReceiptEvent(o.Input.State, id, ReceiptEvent{State: "outcome", Path: marker, Detail: "recovery_required: " + recoveryErr.Error()})
				return fmt.Errorf("manifest publication uncertain; recovery_required: %v; original error: %w", recoveryErr, original)
			}
		}
		if err = recordManifestPostimage(o.Input.State, id); err != nil {
			return fmt.Errorf("manifest committed but identity evidence failed; recovery_required: %w", err)
		}
		if err = recordReceiptEvent(o.Input.State, id, ReceiptEvent{State: "outcome", Detail: "committed"}); err != nil {
			return fmt.Errorf("run committed but receipt finalization failed; recovery_required: %w", err)
		}
		pending, err := observe(marker, false)
		if err != nil || pending.Object.ContentSHA256 != digest(data) {
			return fmt.Errorf("pending record changed after commit; inspect %s", marker)
		}
		if err = os.Remove(marker); err != nil {
			return err
		}
		if err = syncDir(o.Input.State); err != nil {
			return err
		}
		r.Status = "synced"
		return nil
	})
}

func (b *batch) verify(want map[string]plan.ObservedOutput) error {
	if err := b.verifyLegacyEvidence(); err != nil {
		return err
	}
	if b.Revalidate != nil {
		if err := b.Revalidate(); err != nil {
			return err
		}
	}
	for _, source := range b.manifest.LastAppliedRoots {
		sr, err := securefs.OpenRoot(source.Path)
		if err != nil {
			return err
		}
		identity, err := securefs.RootIdentity(sr)
		sr.Close()
		if err != nil || !securefs.SameObject(source.Identity, identity) {
			return fmt.Errorf("source root changed: %s", source.Path)
		}
	}
	for path, before := range want {
		now, err := observe(path, before.Object.Kind == "copy")
		if err != nil {
			return err
		}
		if before != now {
			return fmt.Errorf("destination changed: %s", path)
		}
	}
	snapshot, err := plan.SnapshotSkills(b.Input.Skills, b.Input.Portability.Shared)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(snapshot, b.skills) {
		return fmt.Errorf("source skills changed; retry")
	}
	return nil
}

func (b *batch) backup() error {
	dir := b.report.Backup
	if b.prior.Exists {
		data, err := readFile(b.prior.Object.Destination)
		if err != nil || digest(data) != b.prior.Object.ContentSHA256 {
			return fmt.Errorf("manifest changed before backup")
		}
		if err = writeNew(filepath.Join(dir, "manifest.json"), data); err != nil {
			return err
		}
	}
	for i, op := range b.report.Operations {
		out := filepath.Join(dir, fmt.Sprintf("item-%06d", i))
		before := b.observed[op.Destination].Object
		switch before.Kind {
		case "file":
			data, err := readFile(op.Destination)
			if err != nil || digest(data) != before.ContentSHA256 {
				return fmt.Errorf("file changed before backup: %s", op.Destination)
			}
			if err = writeNew(out, data); err != nil {
				return err
			}
		case "copy":
			hash, err := skillcopy.Stage(op.Destination, out)
			if err != nil || hash != before.ContentSHA256 {
				return fmt.Errorf("copy backup failed for %s: %v", op.Destination, err)
			}
		case "link":
			if err := writeNew(out, []byte(before.Target)); err != nil {
				return err
			}
		}
	}
	return syncDir(dir)
}

func (b *batch) execute(root *os.Root, lock *state.MutationLock) error {
	ops := b.report.Operations
	results := make([]plan.ObservedOutput, len(ops))
	finished := make([]bool, len(ops))
	groups := map[string][]func() error{}
	for i, op := range ops {
		groups[op.Target] = append(groups[op.Target], func() error {
			if err := lock.Revalidate(root); err != nil {
				return err
			}
			id := filepath.Base(b.report.Backup)
			opID := fmt.Sprintf("%06d", i)
			if err := recordReceiptEvent(b.Input.State, id, ReceiptEvent{OperationID: opID, State: "attempted", Path: op.Destination}); err != nil {
				return fmt.Errorf("persist operation attempt: %w", err)
			}
			result, err := b.perform(op)
			observed, observeErr := observe(op.Destination, op.Kind == "copy")
			if observeErr == nil {
				state := "failure-observed"
				if err == nil && sameEvidence(observed, result) {
					state = "observed"
				}
				if recordErr := recordReceiptEvent(b.Input.State, id, ReceiptEvent{OperationID: opID, State: state, Path: op.Destination, Observed: &observed}); recordErr != nil {
					return errors.Join(err, fmt.Errorf("persist operation result: %w", recordErr))
				}
			} else {
				_ = recordReceiptEvent(b.Input.State, id, ReceiptEvent{OperationID: opID, State: "ambiguous", Path: op.Destination, Detail: observeErr.Error()})
			}
			if err != nil {
				return fmt.Errorf("%s: %w", op.Destination, err)
			}
			if observeErr != nil || !sameEvidence(observed, result) {
				return fmt.Errorf("%s: postimage observation differs from operation result", op.Destination)
			}
			results[i] = result
			finished[i] = true
			return nil
		})
	}
	tasks := make([]plan.TargetTask, 0, len(groups))
	for name, steps := range groups {
		tasks = append(tasks, plan.TargetTask{Target: name, Operations: steps})
	}
	outcomes, err := plan.RunTargetWorkers(tasks, b.Workers)
	if err != nil {
		return err
	}
	for i, ok := range finished {
		if !ok {
			continue
		}
		path := ops[i].Destination
		b.report.Completed = append(b.report.Completed, path)
		b.observed[path] = results[i]
		if receipt, ok := b.pendingImports[path]; ok {
			receipt.Output = results[i].Object
			b.imports[path] = receipt
		} else if results[i].Exists {
			b.owned[path] = results[i].Object
		} else {
			delete(b.owned, path)
		}
	}
	for _, outcome := range outcomes {
		if outcome.Status != "complete" {
			err = errors.Join(err, fmt.Errorf("%s %s: %v", outcome.Target, outcome.Status, outcome.Err))
		}
	}
	return err
}

func (b *batch) commit(root *os.Root, lock *state.MutationLock, id string) error {
	if err := b.verify(b.observed); err != nil {
		return err
	}
	if err := lock.Revalidate(root); err != nil {
		return err
	}
	m := b.manifest
	m.Generation = id
	m.LastTransaction = id
	m.Version = 1
	m.ManagedBy = "harness-sync"
	m.Imports = nil
	for _, item := range b.imports {
		m.Imports = append(m.Imports, item)
	}
	sort.Slice(m.Imports, func(i, j int) bool { return m.Imports[i].Output.Destination < m.Imports[j].Output.Destination })
	m.Entries = []state.OwnedEntry{}
	for _, entry := range b.owned {
		m.Entries = append(m.Entries, entry)
	}
	sort.Slice(m.Entries, func(i, j int) bool { return m.Entries[i].Destination < m.Entries[j].Destination })
	data, err := json.Marshal(m)
	if err != nil {
		return err
	}
	if _, err = state.ParseManifest(data); err != nil {
		return err
	}
	if err = writeState(filepath.Join(root.Name(), "manifest.json"), data, b.prior); err != nil {
		return err
	}
	actual, err := state.ReadManifest(root)
	if err != nil || !reflect.DeepEqual(&m, actual) {
		return fmt.Errorf("cannot verify committed manifest: %v", err)
	}
	return nil
}
