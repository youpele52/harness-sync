//go:build darwin || linux

package transaction

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"harness-sync/internal/plan"
	"harness-sync/internal/state"
)

// fixtureBackend exists only in tests. Its name-based publication is not
// race-safe against an active replacement and must never be used by the CLI.
type fixtureBackend struct {
	t                           *testing.T
	base, statePath, targetRoot string
	stateRoot                   *os.Root
	activeLock                  *state.MutationLock
	payloads                    map[string][]byte
	mu                          sync.Mutex
	fail                        string
	crash                       string
	events                      []string
}

func newFixtureBackend(t *testing.T) *fixtureBackend {
	t.Helper()
	base := t.TempDir()
	statePath, targetRoot := filepath.Join(base, "state"), filepath.Join(base, "target")
	for _, dir := range []string{statePath, targetRoot} {
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	root, err := os.OpenRoot(statePath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { root.Close() })
	return &fixtureBackend{t: t, base: base, statePath: statePath, targetRoot: targetRoot, stateRoot: root, payloads: map[string][]byte{}}
}

func (b *fixtureBackend) event(value string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.events = append(b.events, value)
}
func (b *fixtureBackend) takeFailure(value string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.fail != value {
		return false
	}
	b.fail = ""
	return true
}
func (b *fixtureBackend) Lock() (io.Closer, error) {
	lock, err := state.LockMutations(b.stateRoot)
	if err != nil {
		return nil, err
	}
	b.activeLock = lock
	return lock, nil
}
func (b *fixtureBackend) LoadJournal() (*state.Journal, error) { return state.ReadJournal(b.stateRoot) }
func (b *fixtureBackend) LoadManifest() (*state.Manifest, error) {
	return state.ReadManifest(b.stateRoot)
}

func (b *fixtureBackend) Preflight(request Request) error {
	if err := plan.CheckOverlap(request.Input.SourceRoot, []string{b.statePath}); err != nil {
		return err
	}
	if err := plan.CheckOverlaps([]string{request.Input.SourceRoot, b.statePath}, []string{b.targetRoot}); err != nil {
		return err
	}
	for _, op := range request.Journal.Operations {
		relative, err := filepath.Rel(b.targetRoot, op.Destination)
		if err != nil || relative == "." || relative == ".." || relative != filepath.Base(relative) || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
			return fmt.Errorf("fixture destination escaped target")
		}
		actual, err := b.ObserveDestination(op)
		if err != nil || !fixturePrecondition(op, actual) {
			return fmt.Errorf("fixture destination precondition failed")
		}
	}
	return nil
}

func (b *fixtureBackend) RecomputePlanID(request Request) (string, error) {
	input := request.Input
	snapshot, identity, err := plan.SnapshotSourceWithIdentity(input.SourceRoot)
	if err != nil {
		return "", err
	}
	input.Inventory, input.SourceRootIdentity = snapshot, identity
	return plan.ApprovalID(input)
}

func (b *fixtureBackend) ValidateRecovery(request Request, journal state.Journal) error {
	info, err := os.Lstat(b.targetRoot)
	if err != nil || !info.IsDir() {
		return fmt.Errorf("fixture target root is not a real directory")
	}
	for _, op := range journal.Operations {
		if filepath.Dir(op.Destination) != b.targetRoot {
			return fmt.Errorf("fixture recovery destination escaped target")
		}
	}
	id, err := b.RecomputePlanID(request)
	if err != nil || id != journal.PlanID {
		return fmt.Errorf("fixture source changed since review")
	}
	return nil
}

func (b *fixtureBackend) PersistJournal(journal state.Journal) error {
	data, err := json.Marshal(journal)
	if err != nil {
		return err
	}
	if _, err := state.ParseJournal(data); err != nil {
		return err
	}
	current, err := state.ReadJournal(b.stateRoot)
	if err != nil {
		return err
	}
	if current == nil {
		if err := b.atomicFixtureWrite("pending.json", data); err != nil {
			return err
		}
	} else {
		names, err := b.fixtureDeltaNames()
		if err != nil {
			return err
		}
		previousName := "pending.json"
		if len(names) != 0 {
			previousName = names[len(names)-1]
		}
		previous, err := os.ReadFile(filepath.Join(b.statePath, previousName))
		if err != nil {
			return err
		}
		delta, err := state.EncodeJournalDelta(uint64(len(names)+1), previous, *current, journal)
		if err != nil {
			return err
		}
		name := fmt.Sprintf("pending-delta-%016x.json", len(names)+1)
		file, err := os.OpenFile(filepath.Join(b.statePath, name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		if _, err := file.Write(delta); err != nil {
			file.Close()
			return err
		}
		if err := file.Sync(); err != nil {
			file.Close()
			return err
		}
		if err := file.Close(); err != nil {
			return err
		}
		if err := fixtureSyncDirectory(b.statePath); err != nil {
			return err
		}
	}
	b.event("journal")
	return nil
}

func (b *fixtureBackend) fixtureDeltaNames() ([]string, error) {
	entries, err := os.ReadDir(b.statePath)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), "pending-delta-") {
			names = append(names, entry.Name())
		}
	}
	return names, nil
}

func (b *fixtureBackend) PublishManifest(manifest state.Manifest) error {
	data, err := json.Marshal(manifest)
	if err != nil {
		return err
	}
	if _, err := state.ParseManifest(data); err != nil {
		return err
	}
	if err := b.atomicFixtureWrite("manifest.json", data); err != nil {
		return err
	}
	b.event("manifest")
	if b.crash == "after-manifest" {
		os.Exit(42)
	}
	if b.takeFailure("after-manifest") {
		return fmt.Errorf("fixture interruption after manifest")
	}
	return nil
}

func (b *fixtureBackend) atomicFixtureWrite(name string, data []byte) error {
	file, err := os.CreateTemp(b.statePath, ".fixture-txn-")
	if err != nil {
		return err
	}
	temporary := file.Name()
	defer os.Remove(temporary)
	if err := file.Chmod(0600); err != nil {
		file.Close()
		return err
	}
	if _, err := file.Write(data); err != nil {
		file.Close()
		return err
	}
	if err := file.Sync(); err != nil {
		file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	if err := os.Rename(temporary, filepath.Join(b.statePath, name)); err != nil {
		return err
	}
	return fixtureSyncDirectory(b.statePath)
}

func fixtureSyncDirectory(path string) error {
	directory, err := os.Open(path)
	if err != nil {
		return err
	}
	defer directory.Close()
	return directory.Sync()
}

func (b *fixtureBackend) Stage(op state.JournalOperation) (string, error) {
	path := filepath.Join(filepath.Dir(op.Destination), op.StageName)
	switch op.Kind {
	case "file", "copy":
		data, ok := b.payloads[op.Desired]
		if !ok {
			return "", fmt.Errorf("fixture payload missing")
		}
		file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return "", err
		}
		if _, err := file.Write(data); err != nil {
			file.Close()
			return "", err
		}
		if err := file.Sync(); err != nil {
			file.Close()
			return "", err
		}
		if err := file.Close(); err != nil {
			return "", err
		}
	case "link":
		if err := os.Symlink(op.Desired, path); err != nil {
			return "", err
		}
	default:
		return "", fmt.Errorf("fixture stage kind unavailable")
	}
	if err := fixtureSyncDirectory(filepath.Dir(path)); err != nil {
		return "", err
	}
	b.event("stage:" + op.ID)
	if b.crash == "after-stage" {
		os.Exit(42)
	}
	if b.takeFailure("after-stage") {
		return "", fmt.Errorf("fixture interruption before staged evidence")
	}
	observed, err := b.observe(path)
	if err != nil {
		return "", err
	}
	return observed.Identity, nil
}

func (b *fixtureBackend) VerifyStage(op state.JournalOperation) error {
	observed, err := b.ObserveStage(op)
	if err != nil || observed == nil || observed.Identity != op.StagedIdentity || !matchesResult(op, *observed) {
		return fmt.Errorf("fixture staged object changed")
	}
	return nil
}

func (b *fixtureBackend) Publish(op state.JournalOperation) error {
	actual, err := b.ObserveDestination(op)
	if err != nil || !fixturePrecondition(op, actual) {
		return fmt.Errorf("fixture precondition changed")
	}
	stage := filepath.Join(filepath.Dir(op.Destination), op.StageName)
	if op.Action == "create" && op.Kind == "link" {
		err = fixtureRenameNoReplace(stage, op.Destination)
	} else if op.Action == "create" {
		err = os.Link(stage, op.Destination)
	} else {
		err = os.Rename(stage, op.Destination)
	}
	if err != nil {
		return err
	}
	if err := fixtureSyncDirectory(filepath.Dir(op.Destination)); err != nil {
		return err
	}
	b.event("publish:" + op.ID)
	if b.crash == "after-publish" {
		os.Exit(42)
	}
	if b.takeFailure("after-publish") {
		return fmt.Errorf("fixture interruption after publication")
	}
	return nil
}

func (b *fixtureBackend) Delete(op state.JournalOperation) error {
	actual, err := b.ObserveDestination(op)
	if err != nil || !fixturePrecondition(op, actual) {
		return fmt.Errorf("fixture delete precondition changed")
	}
	if err := os.Remove(op.Destination); err != nil {
		return err
	}
	if err := fixtureSyncDirectory(filepath.Dir(op.Destination)); err != nil {
		return err
	}
	b.event("delete:" + op.ID)
	if b.takeFailure("after-delete") {
		return fmt.Errorf("fixture interruption after delete")
	}
	return nil
}
