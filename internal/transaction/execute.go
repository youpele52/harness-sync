package transaction

import (
	"fmt"
	"sort"
	"sync"

	"harness-sync/internal/plan"
	"harness-sync/internal/state"
)

// Execute is inaccessible to production callers without a permit constructor.
// The fixture gate is not evidence of native capability or safe publication.
func Execute(permit *Permit, backend Backend, request Request) (result Result, err error) {
	if permit == nil || !permit.fixtureOnly || backend == nil {
		return Result{}, fmt.Errorf("transaction execution is not enabled")
	}
	journal, groups, err := validateRequest(request)
	if err != nil {
		return Result{}, err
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
	pending, err := backend.LoadJournal()
	if err != nil {
		return Result{}, err
	}
	if pending != nil {
		return Result{}, fmt.Errorf("pending journal requires recovery before a new transaction")
	}
	priorRaw, err := backend.LoadManifest()
	if err != nil {
		return Result{}, err
	}
	prior, err := validatePrior(priorRaw, journal)
	if err != nil {
		return Result{}, err
	}
	if err := validateOwnership(request, journal, prior); err != nil {
		return Result{}, err
	}
	if err := backend.Preflight(request); err != nil {
		return Result{}, err
	}
	currentID, err := backend.RecomputePlanID(request)
	if err != nil || currentID != request.ReviewedPlanID {
		return Result{}, fmt.Errorf("reviewed plan is stale or cannot be revalidated")
	}
	if len(journal.Operations) == 0 {
		if prior != nil && !sameAppliedSource(prior, request) {
			return Result{}, fmt.Errorf("manifest-only source switch requires verified source promotion")
		}
		return Result{Status: "no_op", Targets: []plan.TargetOutcome{}, Stale: remainingStale(request, prior)}, nil
	}
	if err := backend.PersistJournal(journal); err != nil {
		return Result{}, fmt.Errorf("persist initial journal: %w", err)
	}
	coordinator := &journalCoordinator{backend: backend, journal: journal}
	outcomes, err := runGroups(coordinator, groups, request.Workers)
	if err != nil {
		return Result{Status: "partial"}, err
	}
	result = Result{Status: "partial", Targets: outcomes}
	for _, outcome := range outcomes {
		if outcome.Status != "complete" && outcome.Status != "no_op" {
			return result, fmt.Errorf("target %s did not complete: %v", outcome.Target, outcome.Err)
		}
	}
	journal = coordinator.snapshot()
	manifest, err := buildManifest(request, journal, prior, backend)
	if err != nil {
		return result, err
	}
	if err := backend.VerifyManifest(manifest); err != nil {
		return result, err
	}
	if err := coordinator.persistManifest(manifest); err != nil {
		return result, err
	}
	journal = coordinator.snapshot()
	if err := coordinator.verifyPersisted(); err != nil {
		return result, err
	}
	if err := backend.PublishManifest(manifest); err != nil {
		return result, err
	}
	if err := backend.VerifyManifest(manifest); err != nil {
		return result, err
	}
	if err := backend.VerifyJournal(journal); err != nil {
		return result, fmt.Errorf("durable journal changed: %w", err)
	}
	if err := backend.CleanupStages(journal, manifest); err != nil {
		return result, err
	}
	if err := backend.ClearJournal(journal, manifest); err != nil {
		return result, err
	}
	result.Status = "complete"
	result.Stale = remainingStale(request, &manifest)
	return result, nil
}

func runGroups(coordinator *journalCoordinator, groups map[string][]string, workers int) ([]plan.TargetOutcome, error) {
	targets := make([]plan.TargetTask, 0, len(groups))
	for target, ids := range groups {
		operations := make([]func() error, 0, len(ids))
		for _, id := range ids {
			operationID := id
			operations = append(operations, func() error { return coordinator.perform(operationID) })
		}
		targets = append(targets, plan.TargetTask{Target: target, Operations: operations})
	}
	sort.Slice(targets, func(i, j int) bool { return targets[i].Target < targets[j].Target })
	return plan.RunTargetWorkers(targets, workers)
}

type journalCoordinator struct {
	mu      sync.Mutex
	backend Backend
	journal state.Journal
}

func (c *journalCoordinator) snapshot() state.Journal {
	c.mu.Lock()
	defer c.mu.Unlock()
	result := c.journal
	result.Operations = append([]state.JournalOperation{}, c.journal.Operations...)
	return result
}

func (c *journalCoordinator) persistManifest(manifest state.Manifest) error {
	digest, err := manifestDigest(manifest)
	if err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	next := c.journal
	if next.ManifestSHA256 != "" {
		if next.ManifestSHA256 != digest {
			return fmt.Errorf("journal already binds a different manifest")
		}
		return nil
	}
	next.ManifestSHA256 = digest
	if err := state.ValidateJournalAdvance(c.journal, next); err != nil {
		return err
	}
	if err := c.backend.PersistJournal(next); err != nil {
		return fmt.Errorf("persist final manifest digest: %w", err)
	}
	c.journal = next
	return nil
}

func (c *journalCoordinator) find(id string) (state.JournalOperation, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, op := range c.journal.Operations {
		if op.ID == id {
			return op, true
		}
	}
	return state.JournalOperation{}, false
}

func (c *journalCoordinator) persist(op state.JournalOperation) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	next := c.journal
	next.Operations = append([]state.JournalOperation{}, c.journal.Operations...)
	found := false
	for i := range next.Operations {
		if next.Operations[i].ID == op.ID {
			next.Operations[i] = op
			found = true
			break
		}
	}
	if !found {
		return fmt.Errorf("journal operation disappeared")
	}
	if err := state.ValidateJournalAdvance(c.journal, next); err != nil {
		return err
	}
	if err := c.backend.PersistJournal(next); err != nil {
		return err
	}
	c.journal = next
	return nil
}

func (c *journalCoordinator) verifyPersisted() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.backend.VerifyJournal(c.journal); err != nil {
		return fmt.Errorf("durable journal changed: %w", err)
	}
	return nil
}

func (c *journalCoordinator) perform(id string) error {
	if err := c.verifyPersisted(); err != nil {
		return err
	}
	op, found := c.find(id)
	if !found {
		return fmt.Errorf("journal operation not found")
	}
	if op.Action == "delete" {
		if err := c.backend.Delete(op); err != nil {
			return err
		}
		observed, err := c.backend.ObserveDestination(op)
		if err != nil || observed.Kind != "absent" {
			return fmt.Errorf("deleted destination could not be verified absent")
		}
		return nil
	}
	identity := op.StagedIdentity
	if !op.StageEvidenceRecorded {
		var err error
		identity, err = c.backend.Stage(op)
		if err != nil {
			return err
		}
		if identity == "" {
			return fmt.Errorf("staged identity is unavailable")
		}
		op.StagedIdentity, op.StageEvidenceRecorded = identity, true
		if err := c.backend.VerifyStage(op); err != nil {
			return err
		}
		if err := c.persist(op); err != nil {
			return fmt.Errorf("persist staged evidence: %w", err)
		}
	} else if err := c.backend.VerifyStage(op); err != nil {
		return err
	}
	if err := c.verifyPersisted(); err != nil {
		return err
	}
	if err := c.backend.Publish(op); err != nil {
		return err
	}
	observed, err := c.backend.ObserveDestination(op)
	if err != nil || observed.Identity != identity || !matchesResult(op, observed) {
		return fmt.Errorf("published object did not match staged identity")
	}
	op.CompletionRecorded = true
	if err := c.persist(op); err != nil {
		return fmt.Errorf("persist completion evidence: %w", err)
	}
	return nil
}
