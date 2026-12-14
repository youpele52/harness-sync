// Package transaction contains gated transaction orchestration. It is not wired
// to the CLI and has no production authorization constructor.
package transaction

import (
	"io"

	"harness-sync/internal/plan"
	"harness-sync/internal/securefs"
	"harness-sync/internal/state"
)

// Permit has no production constructor until native validation and a race-safe
// platform publication design are complete.
type Permit struct{ fixtureOnly bool }

type Work struct {
	Target      string
	OperationID string
}

type Request struct {
	Input          plan.ApprovalInput
	ReviewedPlanID string
	Journal        state.Journal
	Work           []Work
	SourceRoots    []state.SourceRoot
	NextGeneration string
	Workers        int
}

type Result struct {
	Status  string
	Targets []plan.TargetOutcome
	Stale   []string
}

// Backend contracts must be satisfied under the same mutation lock. Returning
// from PersistJournal or PublishManifest means the bytes and parent directory
// are durable. VerifyJournal must revalidate the exact durable record and lock. Stage must durably create an exclusive object without touching
// the destination; Publish and Delete must atomically enforce preconditions.
// VerifyManifest must independently verify all result and preserved records.
// CleanupStages may remove only exact identity-matched stages after manifest
// publication; ClearJournal must verify the durable transaction before removal.
// No production implementation is available.
type Backend interface {
	Lock() (io.Closer, error)
	Preflight(Request) error
	RecomputePlanID(Request) (string, error)
	ValidateRecovery(Request, state.Journal) error
	LoadJournal() (*state.Journal, error)
	LoadManifest() (*state.Manifest, error)
	PersistJournal(state.Journal) error
	VerifyJournal(state.Journal) error
	Stage(state.JournalOperation) (string, error)
	VerifyStage(state.JournalOperation) error
	Publish(state.JournalOperation) error
	Delete(state.JournalOperation) error
	ObserveDestination(state.JournalOperation) (securefs.Observation, error)
	ObserveRecoveryDestination(state.JournalOperation, Request, *state.Manifest) (securefs.Observation, error)
	ObserveStage(state.JournalOperation) (*securefs.Observation, error)
	PublishManifest(state.Manifest) error
	VerifyManifest(state.Manifest) error
	CleanupStages(state.Journal, state.Manifest) error
	ClearJournal(state.Journal, state.Manifest) error
}
