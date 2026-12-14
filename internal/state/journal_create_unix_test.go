//go:build darwin || linux

package state

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func fixtureInitialJournal(base string) Journal {
	return Journal{Version: 2, Transaction: "fixture", PlanID: strings.Repeat("b", 64), ManifestGeneration: "absent", Operations: []JournalOperation{{ID: "one", Destination: filepath.Join(base, "target"), Action: "create", Kind: "file", Precondition: JournalPrecondition{Kind: "absent"}, StageName: ".harness-sync-stage-" + strings.Repeat("c", 32), Desired: strings.Repeat("a", 64)}}}
}

func TestSyncJournalFileRejectsClosedDescriptor(t *testing.T) {
	file, err := os.CreateTemp(t.TempDir(), "journal")
	if err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	if err := syncJournalFile(file); err == nil {
		t.Fatal("closed journal descriptor was accepted")
	}
}

func TestCreateInitialJournalExclusiveAndLocked(t *testing.T) {
	base := t.TempDir()
	root, err := os.OpenRoot(base)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	journal := fixtureInitialJournal(base)
	if err := createInitialJournal(root, nil, journal); err == nil {
		t.Fatal("missing lock accepted")
	}
	if _, err := os.Lstat(filepath.Join(base, "pending.json")); !os.IsNotExist(err) {
		t.Fatalf("unexpected journal: %v", err)
	}
	lock, err := LockMutations(root)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if err := createInitialJournal(root, lock, journal); err != nil {
		t.Fatal(err)
	}
	actual, err := ReadJournal(root)
	if err != nil || actual == nil || !reflect.DeepEqual(*actual, journal) {
		t.Fatalf("journal %+v: %v", actual, err)
	}
	before, err := os.ReadFile(filepath.Join(base, "pending.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := createInitialJournal(root, lock, journal); err == nil {
		t.Fatal("existing journal overwritten")
	}
	after, err := os.ReadFile(filepath.Join(base, "pending.json"))
	if err != nil || string(before) != string(after) {
		t.Fatalf("existing journal changed: %v", err)
	}
}

func TestJournalVerificationDetectsDriftAndClosedLock(t *testing.T) {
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
	journal := fixtureInitialJournal(base)
	if err := createInitialJournal(root, lock, journal); err != nil {
		t.Fatal(err)
	}
	writer := &AtomicJournalWriter{root: root, lock: lock}
	if err := writer.Verify(journal); err != nil {
		t.Fatalf("verify journal: %v", err)
	}
	changed := journal
	changed.Transaction = "changed"
	if err := writer.Verify(changed); err == nil {
		t.Fatal("changed journal accepted")
	}
	if err := lock.Close(); err != nil {
		t.Fatal(err)
	}
	if err := writer.Verify(journal); err == nil {
		t.Fatal("closed lock accepted")
	}
}

func TestCreateInitialJournalRejectsForeignAndInvalidState(t *testing.T) {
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
	journal := fixtureInitialJournal(base)
	journal.Operations[0].StagedIdentity = "not-initial"
	if err := createInitialJournal(root, lock, journal); err == nil {
		t.Fatal("initial completion evidence accepted")
	}
	foreign := filepath.Join(base, "foreign")
	if err := os.WriteFile(foreign, []byte("user data"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(foreign, filepath.Join(base, "pending.json")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	if err := createInitialJournal(root, lock, fixtureInitialJournal(base)); err == nil {
		t.Fatal("foreign journal symlink accepted")
	}
	data, err := os.ReadFile(foreign)
	if err != nil || string(data) != "user data" {
		t.Fatalf("foreign data changed: %v", err)
	}
}

func TestCreateInitialJournalPreservesInterruptedIntent(t *testing.T) {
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
	path := filepath.Join(base, "pending.json")
	if err := os.WriteFile(path, []byte(`{"version":`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadJournal(root); err == nil {
		t.Fatal("partial journal accepted")
	}
	if err := createInitialJournal(root, lock, fixtureInitialJournal(base)); err == nil {
		t.Fatal("partial journal overwritten")
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != `{"version":` {
		t.Fatalf("partial journal changed: %v", err)
	}
}

func TestCreateInitialJournalRejectsLockFromAnotherRoot(t *testing.T) {
	first, second := t.TempDir(), t.TempDir()
	firstRoot, err := os.OpenRoot(first)
	if err != nil {
		t.Fatal(err)
	}
	defer firstRoot.Close()
	secondRoot, err := os.OpenRoot(second)
	if err != nil {
		t.Fatal(err)
	}
	defer secondRoot.Close()
	lock, err := LockMutations(firstRoot)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if err := createInitialJournal(secondRoot, lock, fixtureInitialJournal(second)); err == nil {
		t.Fatal("other state root lock accepted")
	}
	if _, err := os.Lstat(filepath.Join(second, "pending.json")); !os.IsNotExist(err) {
		t.Fatalf("unexpected journal: %v", err)
	}
}
