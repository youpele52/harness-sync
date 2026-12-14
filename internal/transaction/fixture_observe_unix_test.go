//go:build darwin || linux

package transaction

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"

	"harness-sync/internal/securefs"
	"harness-sync/internal/state"
)

func (b *fixtureBackend) VerifyJournal(expected state.Journal) error {
	if err := b.activeLock.Revalidate(b.stateRoot); err != nil {
		return err
	}
	for _, op := range expected.Operations {
		if op.StageEvidenceRecorded && !op.CompletionRecorded && b.takeFailure("journal-prepublish-drift") {
			return fmt.Errorf("fixture journal drift")
		}
	}
	current, err := state.ReadJournal(b.stateRoot)
	if err != nil || current == nil || !reflect.DeepEqual(*current, expected) {
		return fmt.Errorf("fixture journal is missing or changed")
	}
	return nil
}

func (b *fixtureBackend) observe(path string) (securefs.Observation, error) {
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return securefs.Observation{}, err
	}
	defer root.Close()
	parent, err := securefs.OpenParentNoFollow(root, filepath.Base(path))
	if err != nil {
		return securefs.Observation{}, err
	}
	defer parent.Close()
	return parent.Observe()
}

func (b *fixtureBackend) ObserveDestination(op state.JournalOperation) (securefs.Observation, error) {
	return b.observe(op.Destination)
}
func (b *fixtureBackend) ObserveRecoveryDestination(op state.JournalOperation, _ Request, _ *state.Manifest) (securefs.Observation, error) {
	return b.ObserveDestination(op)
}
func (b *fixtureBackend) ObserveStage(op state.JournalOperation) (*securefs.Observation, error) {
	value, err := b.observe(filepath.Join(filepath.Dir(op.Destination), op.StageName))
	return &value, err
}

func fixturePrecondition(op state.JournalOperation, actual securefs.Observation) bool {
	p := op.Precondition
	if p.Kind == "absent" {
		return actual.Kind == "absent"
	}
	if p.Identity == "" || p.Identity != actual.Identity {
		return false
	}
	switch p.Kind {
	case "file", "copy":
		return actual.Kind == "file" && actual.ContentSHA256 == p.ContentSHA256
	case "link":
		if actual.Kind != "link" {
			return false
		}
		target := actual.LinkTarget
		if !filepath.IsAbs(target) {
			target = filepath.Join(filepath.Dir(op.Destination), target)
		}
		return filepath.Clean(target) == p.Target
	default:
		return false
	}
}

func (b *fixtureBackend) VerifyManifest(manifest state.Manifest) error {
	for _, record := range manifest.Entries {
		relative, err := filepath.Rel(b.targetRoot, record.Destination)
		if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
			continue
		}
		actual, err := b.observe(record.Destination)
		if err != nil {
			return err
		}
		observed := state.OwnedEntry{Destination: record.Destination, Kind: record.Kind, Identity: actual.Identity}
		switch record.Kind {
		case "file", "copy":
			if actual.Kind != "file" {
				return fmt.Errorf("fixture content kind changed")
			}
			observed.ContentSHA256 = actual.ContentSHA256
		case "link":
			if actual.Kind != "link" {
				return fmt.Errorf("fixture link kind changed")
			}
			observed.Target = actual.LinkTarget
			if !filepath.IsAbs(observed.Target) {
				observed.Target = filepath.Clean(filepath.Join(filepath.Dir(record.Destination), observed.Target))
			}
		case "directory":
			if actual.Kind != "directory" {
				return fmt.Errorf("fixture directory kind changed")
			}
		default:
			return fmt.Errorf("fixture record kind unsupported")
		}
		if !state.MatchesOwned(&record, observed) {
			return fmt.Errorf("fixture manifest record drifted")
		}
	}
	return nil
}

func (b *fixtureBackend) CleanupStages(journal state.Journal, manifest state.Manifest) error {
	if b.takeFailure("before-cleanup") {
		return fmt.Errorf("fixture interruption before cleanup")
	}
	current, err := state.ReadManifest(b.stateRoot)
	if err != nil || current == nil || !reflect.DeepEqual(*current, manifest) {
		return fmt.Errorf("fixture manifest not durable before cleanup")
	}
	for _, op := range journal.Operations {
		if op.Action == "delete" {
			continue
		}
		stage, err := b.ObserveStage(op)
		if err != nil {
			return err
		}
		if stage.Kind == "absent" {
			continue
		}
		if !op.StageEvidenceRecorded || stage.Identity != op.StagedIdentity || !matchesResult(op, *stage) {
			return fmt.Errorf("fixture stage ownership is uncertain")
		}
		if err := os.Remove(filepath.Join(filepath.Dir(op.Destination), op.StageName)); err != nil {
			return err
		}
		if err := fixtureSyncDirectory(filepath.Dir(op.Destination)); err != nil {
			return err
		}
	}
	b.event("cleanup")
	return nil
}

func (b *fixtureBackend) ClearJournal(journal state.Journal, manifest state.Manifest) error {
	currentJournal, err := state.ReadJournal(b.stateRoot)
	if err != nil || currentJournal == nil || !reflect.DeepEqual(*currentJournal, journal) {
		return fmt.Errorf("fixture journal changed before clearing")
	}
	currentManifest, err := state.ReadManifest(b.stateRoot)
	if err != nil || currentManifest == nil || !reflect.DeepEqual(*currentManifest, manifest) {
		return fmt.Errorf("fixture manifest changed before clearing")
	}
	if err := os.Remove(filepath.Join(b.statePath, "pending.json")); err != nil {
		return err
	}
	names, err := os.ReadDir(b.statePath)
	if err != nil {
		return err
	}
	for _, entry := range names {
		if strings.HasPrefix(entry.Name(), "pending-delta-") {
			if err := os.Remove(filepath.Join(b.statePath, entry.Name())); err != nil {
				return err
			}
		}
	}
	if err := fixtureSyncDirectory(b.statePath); err != nil {
		return err
	}
	b.event("clear")
	return nil
}

func fixtureHash(data []byte) string { sum := sha256.Sum256(data); return hex.EncodeToString(sum[:]) }
func fixtureCloneJournal(journal state.Journal) state.Journal {
	data, _ := json.Marshal(journal)
	var result state.Journal
	_ = json.Unmarshal(data, &result)
	return result
}
