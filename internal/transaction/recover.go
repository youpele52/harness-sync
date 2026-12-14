package transaction

import (
	"encoding/json"
	"fmt"
	"reflect"

	"harness-sync/internal/plan"
	"harness-sync/internal/securefs"
	"harness-sync/internal/state"
)

// Recover is gated exactly like Execute. It never adopts an object solely
// because content or link targets match, and leaves uncertain deletions intact.
func Recover(permit *Permit, backend Backend, request Request) (result Result, err error) {
	if permit == nil || !permit.fixtureOnly || backend == nil {
		return Result{}, fmt.Errorf("transaction recovery is not enabled")
	}
	initial, groups, err := validateRequest(request)
	if err != nil {
		return Result{}, err
	}
	if len(initial.Operations) == 0 {
		return Result{}, fmt.Errorf("manifest-only transaction recovery is not implemented")
	}
	lock, err := backend.Lock()
	if err != nil {
		return Result{}, err
	}
	if lock == nil {
		return Result{}, fmt.Errorf("mutation lock was not acquired")
	}
	defer func() {
		if closeErr := lock.Close(); closeErr != nil && err == nil {
			result.Status, err = "lock_error", closeErr
		}
	}()
	stored, err := backend.LoadJournal()
	if err != nil {
		return Result{}, err
	}
	if stored == nil {
		return Result{Status: "no_pending"}, nil
	}
	data, err := json.Marshal(stored)
	if err != nil {
		return Result{}, err
	}
	journal, err := state.ParseJournal(data)
	if err != nil {
		return Result{}, err
	}
	if !sameJournalIntent(initial, journal) {
		return Result{}, fmt.Errorf("pending journal differs from reviewed transaction")
	}
	if err := backend.ValidateRecovery(request, journal); err != nil {
		return Result{}, err
	}
	manifest, err := backend.LoadManifest()
	if err != nil {
		return Result{}, err
	}
	committed := manifest != nil && manifest.LastTransaction == journal.Transaction && manifest.Generation != journal.ManifestGeneration
	if committed {
		digest, err := manifestDigest(*manifest)
		if err != nil || journal.ManifestSHA256 == "" || digest != journal.ManifestSHA256 || manifest.Generation != request.NextGeneration || manifest.LastAppliedSource != request.Input.Source || !reflect.DeepEqual(manifest.LastAppliedRoots, request.SourceRoots) {
			return Result{}, fmt.Errorf("committed manifest is not the journal-bound result")
		}
	}
	decisions := map[string]plan.RecoveryDecision{}
	for _, op := range journal.Operations {
		destination, err := backend.ObserveRecoveryDestination(op, request, manifest)
		if err != nil {
			return Result{}, err
		}
		var stage = (*securefs.Observation)(nil)
		if !committed && op.Action != "delete" {
			stage, err = backend.ObserveStage(op)
			if err != nil {
				return Result{}, err
			}
		}
		decision, err := plan.EvaluateRecovery(journal, op, destination, stage, manifest, true, true)
		if err != nil {
			return Result{}, err
		}
		if decision == plan.RecoveryConflict || (committed && decision != plan.RecoveryFinalize) {
			return Result{}, fmt.Errorf("recovery conflict for %s", op.Destination)
		}
		decisions[op.ID] = decision
	}
	if committed {
		if err := backend.VerifyManifest(*manifest); err != nil {
			return Result{}, err
		}
		if err := backend.VerifyJournal(journal); err != nil {
			return Result{}, fmt.Errorf("durable journal changed: %w", err)
		}
		if err := backend.CleanupStages(journal, *manifest); err != nil {
			return Result{}, err
		}
		if err := backend.ClearJournal(journal, *manifest); err != nil {
			return Result{}, err
		}
		return Result{Status: "recovered_committed", Targets: []plan.TargetOutcome{}, Stale: remainingStale(request, manifest)}, nil
	}
	prior, err := validatePrior(manifest, journal)
	if err != nil {
		return Result{}, err
	}
	if err := validateOwnership(request, journal, prior); err != nil {
		return Result{}, err
	}
	coordinator := &journalCoordinator{backend: backend, journal: journal}
	for _, op := range journal.Operations {
		if decisions[op.ID] == plan.RecoveryRecognize && !op.CompletionRecorded {
			op.CompletionRecorded = true
			if err := coordinator.persist(op); err != nil {
				return Result{}, err
			}
		}
	}
	retry := map[string][]string{}
	for target, ids := range groups {
		for _, id := range ids {
			if decisions[id] == plan.RecoveryRetry {
				retry[target] = append(retry[target], id)
			}
		}
	}
	outcomes, err := runGroups(coordinator, retry, request.Workers)
	if err != nil {
		return Result{Status: "partial"}, err
	}
	result = Result{Status: "partial", Targets: outcomes}
	for _, outcome := range outcomes {
		if outcome.Status != "complete" && outcome.Status != "no_op" {
			return result, fmt.Errorf("target %s did not recover: %v", outcome.Target, outcome.Err)
		}
	}
	journal = coordinator.snapshot()
	next, err := buildManifest(request, journal, prior, backend)
	if err != nil {
		return result, err
	}
	if err := backend.VerifyManifest(next); err != nil {
		return result, err
	}
	if err := coordinator.persistManifest(next); err != nil {
		return result, err
	}
	journal = coordinator.snapshot()
	if err := coordinator.verifyPersisted(); err != nil {
		return result, err
	}
	if err := backend.PublishManifest(next); err != nil {
		return result, err
	}
	if err := backend.VerifyManifest(next); err != nil {
		return result, err
	}
	if err := backend.VerifyJournal(journal); err != nil {
		return result, fmt.Errorf("durable journal changed: %w", err)
	}
	if err := backend.CleanupStages(journal, next); err != nil {
		return result, err
	}
	if err := backend.ClearJournal(journal, next); err != nil {
		return result, err
	}
	result.Status = "recovered"
	result.Stale = remainingStale(request, &next)
	return result, nil
}

func sameJournalIntent(initial, stored state.Journal) bool {
	if initial.Version != stored.Version || initial.Transaction != stored.Transaction || initial.PlanID != stored.PlanID || initial.ManifestGeneration != stored.ManifestGeneration || len(initial.Operations) != len(stored.Operations) {
		return false
	}
	for i := range stored.Operations {
		item := stored.Operations[i]
		item.StagedIdentity, item.StageEvidenceRecorded, item.CompletionRecorded = "", false, false
		if !reflect.DeepEqual(initial.Operations[i], item) {
			return false
		}
	}
	return true
}
