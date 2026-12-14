//go:build darwin || linux

package transaction

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"harness-sync/internal/state"
)

func TestFixturePruneRequiresReviewAndPreservesForeignReplacement(t *testing.T) {
	backend := newFixtureBackend(t)
	first := fixtureCreateRequest(t, backend)
	if _, err := Execute(&Permit{fixtureOnly: true}, backend, first); err != nil {
		t.Fatal(err)
	}
	prior, err := backend.LoadManifest()
	if err != nil || prior == nil {
		t.Fatal(err)
	}
	newSource := filepath.Join(backend.base, "source-b")
	if err := os.Mkdir(newSource, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(newSource, "input"), []byte("new source"), 0600); err != nil {
		t.Fatal(err)
	}
	old := prior.Entries[0]
	op := state.JournalOperation{ID: "prune", Destination: old.Destination, Action: "delete", Kind: "file", Precondition: state.JournalPrecondition{Kind: "file", Identity: old.Identity, ContentSHA256: old.ContentSHA256}}
	request := fixtureFollowupRequest(t, backend, newSource, prior, op, true)
	if err := os.Rename(old.Destination, filepath.Join(backend.base, "old-owned")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(old.Destination, []byte("generated fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Execute(&Permit{fixtureOnly: true}, backend, request); err == nil {
		t.Fatal("foreign replacement pruned")
	}
	if data, err := os.ReadFile(old.Destination); err != nil || string(data) != "generated fixture" {
		t.Fatalf("foreign content changed: %v", err)
	}
}

func TestFixtureInterruptedDeleteRequiresConflict(t *testing.T) {
	backend := newFixtureBackend(t)
	first := fixtureCreateRequest(t, backend)
	if _, err := Execute(&Permit{fixtureOnly: true}, backend, first); err != nil {
		t.Fatal(err)
	}
	prior, err := backend.LoadManifest()
	if err != nil || prior == nil {
		t.Fatal(err)
	}
	newSource := filepath.Join(backend.base, "source-b")
	if err := os.Mkdir(newSource, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(newSource, "input"), []byte("new source"), 0600); err != nil {
		t.Fatal(err)
	}
	old := prior.Entries[0]
	op := state.JournalOperation{ID: "prune", Destination: old.Destination, Action: "delete", Kind: "file", Precondition: state.JournalPrecondition{Kind: "file", Identity: old.Identity, ContentSHA256: old.ContentSHA256}}
	request := fixtureFollowupRequest(t, backend, newSource, prior, op, true)
	backend.fail = "after-delete"
	if _, err := Execute(&Permit{fixtureOnly: true}, backend, request); err == nil {
		t.Fatal("fixture interruption did not occur")
	}
	if _, err := Recover(&Permit{fixtureOnly: true}, backend, request); err == nil || !strings.Contains(err.Error(), "recovery conflict") {
		t.Fatalf("uncertain delete accepted: %v", err)
	}
	if pending, err := backend.LoadJournal(); err != nil || pending == nil {
		t.Fatalf("uncertain journal cleared: %+v %v", pending, err)
	}
}
