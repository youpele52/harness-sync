//go:build darwin || linux

package state

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestReadJournalRevisionsUseLatestValidatedEvidence(t *testing.T) {
	base := t.TempDir()
	root, err := os.OpenRoot(base)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	initial := fixtureInitialJournal(base)
	initial.Version = 1
	data, err := json.Marshal(initial)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(base, "pending.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
	next := initial
	next.Operations = append([]JournalOperation{}, initial.Operations...)
	next.Operations[0].StagedIdentity, next.Operations[0].StageEvidenceRecorded = "fixture-id", true
	revision, err := EncodeJournalRevision(1, data, next)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(base, "pending-rev-0000000000000001.json")
	if err := os.WriteFile(path, revision, 0600); err != nil {
		t.Fatal(err)
	}
	current, err := ReadJournal(root)
	if err != nil || current == nil || !current.Operations[0].StageEvidenceRecorded || current.Operations[0].StagedIdentity != "fixture-id" {
		t.Fatalf("current %+v: %v", current, err)
	}
}

func TestReadJournalRevisionsRejectOrphansAndForeignEntries(t *testing.T) {
	for _, scenario := range []string{"orphan", "gap", "malformed", "symlink", "case-alias"} {
		t.Run(scenario, func(t *testing.T) {
			if scenario == "case-alias" && runtime.GOOS != "darwin" {
				t.Skip("case aliases are platform-specific")
			}
			base := t.TempDir()
			root, err := os.OpenRoot(base)
			if err != nil {
				t.Fatal(err)
			}
			defer root.Close()
			if scenario != "orphan" {
				legacy := fixtureInitialJournal(base)
				legacy.Version = 1
				data, err := json.Marshal(legacy)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(base, "pending.json"), data, 0600); err != nil {
					t.Fatal(err)
				}
			}
			name := "pending-rev-0000000000000001.json"
			if scenario == "gap" {
				name = "pending-rev-0000000000000002.json"
			}
			if scenario == "malformed" {
				name = "pending-rev-foreign"
			}
			if scenario == "case-alias" {
				name = "PENDING-REV-0000000000000001.JSON"
			}
			path := filepath.Join(base, name)
			if scenario == "symlink" {
				foreign := filepath.Join(base, "user-file")
				if err := os.WriteFile(foreign, []byte("foreign"), 0600); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(foreign, path); err != nil {
					t.Skipf("symlinks unavailable: %v", err)
				}
			} else if err := os.WriteFile(path, []byte("foreign"), 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := ReadJournal(root); err == nil {
				t.Fatal("unsafe revision state accepted")
			}
			if _, err := os.Lstat(path); err != nil {
				t.Fatalf("foreign revision removed: %v", err)
			}
		})
	}
}

func TestReadJournalRejectsMixedLegacyAndDeltaHistories(t *testing.T) {
	base := t.TempDir()
	root, err := os.OpenRoot(base)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	legacy := fixtureInitialJournal(base)
	legacy.Version = 1
	data, err := json.Marshal(legacy)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(base, "pending.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{journalRevisionName(1), journalDeltaName(1)} {
		if err := os.WriteFile(filepath.Join(base, name), []byte("not parsed"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := ReadJournal(root); err == nil {
		t.Fatal("mixed full-record and delta histories accepted")
	}
}
