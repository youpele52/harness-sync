//go:build linux

package state

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
)

func TestAtomicJournalDeltaLinuxFixture(t *testing.T) {
	base := t.TempDir()
	root, err := os.OpenRoot(base)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	lock, err := LockMutations(root)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	initial := fixtureInitialJournal(base)
	writer := &AtomicJournalWriter{root: root, lock: lock}
	if err := writer.Persist(initial); err != nil {
		if errors.Is(err, unix.EOPNOTSUPP) || errors.Is(err, unix.EPERM) || errors.Is(err, unix.EINVAL) || errors.Is(err, unix.ENOSYS) {
			t.Skipf("atomic journal unavailable: %v", err)
		}
		t.Fatal(err)
	}
	staged := initial
	staged.Operations = append([]JournalOperation{}, initial.Operations...)
	staged.Operations[0].StagedIdentity, staged.Operations[0].StageEvidenceRecorded = "fixture-id", true
	if err := writer.Persist(staged); err != nil {
		t.Fatal(err)
	}
	completed := staged
	completed.Operations = append([]JournalOperation{}, staged.Operations...)
	completed.Operations[0].CompletionRecorded = true
	if err := writer.Persist(completed); err != nil {
		t.Fatal(err)
	}
	actual, err := ReadJournal(root)
	if err != nil || actual == nil || !actual.Operations[0].CompletionRecorded {
		t.Fatalf("journal %+v: %v", actual, err)
	}
	if err := writer.Verify(completed); err != nil {
		t.Fatalf("verify current journal: %v", err)
	}
	if err := writer.Verify(staged); err == nil {
		t.Fatal("outdated journal accepted")
	}
	if err := writer.Persist(staged); err == nil {
		t.Fatal("journal evidence rollback accepted")
	}
	foreign := filepath.Join(base, journalDeltaName(3))
	if err := os.WriteFile(foreign, []byte("foreign"), 0600); err != nil {
		t.Fatal(err)
	}
	final := completed
	final.ManifestSHA256 = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	if err := writer.Persist(final); err == nil {
		t.Fatal("foreign delta overwritten")
	}
	if data, err := os.ReadFile(foreign); err != nil || string(data) != "foreign" {
		t.Fatalf("foreign delta changed: %v", err)
	}
}

func TestAtomicJournalWriterDoesNotAdvanceStandaloneV1Pending(t *testing.T) {
	base := t.TempDir()
	root, err := os.OpenRoot(base)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	lock, err := LockMutations(root)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	legacy := fixtureInitialJournal(base)
	legacy.Version = 1
	data, err := json.Marshal(legacy)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(base, "pending.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
	next := legacy
	next.Operations = append([]JournalOperation(nil), legacy.Operations...)
	next.Operations[0].StageEvidenceRecorded, next.Operations[0].StagedIdentity = true, "legacy-stage-id"
	writer := &AtomicJournalWriter{root: root, lock: lock}
	if err := writer.Persist(next); err == nil {
		t.Fatal("standalone v1 pending journal was advanced")
	}
	if _, err := os.Lstat(filepath.Join(base, journalDeltaName(1))); !os.IsNotExist(err) {
		t.Fatalf("v1 pending journal created a delta: %v", err)
	}
	got, err := ReadJournal(root)
	if err != nil || got == nil || got.Version != 1 || got.Operations[0].StageEvidenceRecorded {
		t.Fatalf("legacy pending journal changed: %+v %v", got, err)
	}
}
