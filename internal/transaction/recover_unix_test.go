//go:build darwin || linux

package transaction

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFixtureRecoveryRecognizesPublishedStagedIdentity(t *testing.T) {
	backend := newFixtureBackend(t)
	request := fixtureCreateRequest(t, backend)
	backend.fail = "after-publish"
	if _, err := Execute(&Permit{fixtureOnly: true}, backend, request); err == nil {
		t.Fatal("fixture interruption did not occur")
	}
	pending, err := backend.LoadJournal()
	if err != nil || pending == nil || !pending.Operations[0].StageEvidenceRecorded || pending.Operations[0].CompletionRecorded {
		t.Fatalf("pending %+v: %v", pending, err)
	}
	result, err := Recover(&Permit{fixtureOnly: true}, backend, request)
	if err != nil || result.Status != "recovered" {
		t.Fatalf("recovery %+v: %v", result, err)
	}
	if pending, err := backend.LoadJournal(); err != nil || pending != nil {
		t.Fatalf("pending %+v: %v", pending, err)
	}
}

func TestFixtureRecoveryRejectsUnprovenStageAndForeignReplacement(t *testing.T) {
	t.Run("stage before evidence", func(t *testing.T) {
		backend := newFixtureBackend(t)
		request := fixtureCreateRequest(t, backend)
		backend.fail = "after-stage"
		if _, err := Execute(&Permit{fixtureOnly: true}, backend, request); err == nil {
			t.Fatal("fixture interruption did not occur")
		}
		if _, err := Recover(&Permit{fixtureOnly: true}, backend, request); err == nil || !strings.Contains(err.Error(), "recovery conflict") {
			t.Fatalf("unproven stage accepted: %v", err)
		}
		stage := filepath.Join(filepath.Dir(request.Journal.Operations[0].Destination), request.Journal.Operations[0].StageName)
		if _, err := os.Lstat(stage); err != nil {
			t.Fatalf("uncertain stage removed: %v", err)
		}
	})
	t.Run("same-content foreign destination", func(t *testing.T) {
		backend := newFixtureBackend(t)
		request := fixtureCreateRequest(t, backend)
		backend.fail = "after-publish"
		if _, err := Execute(&Permit{fixtureOnly: true}, backend, request); err == nil {
			t.Fatal("fixture interruption did not occur")
		}
		destination := request.Journal.Operations[0].Destination
		if err := os.Rename(destination, filepath.Join(backend.base, "old-output")); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(destination, []byte("generated fixture"), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := Recover(&Permit{fixtureOnly: true}, backend, request); err == nil || !strings.Contains(err.Error(), "recovery conflict") {
			t.Fatalf("foreign destination accepted: %v", err)
		}
		if data, err := os.ReadFile(destination); err != nil || string(data) != "generated fixture" {
			t.Fatalf("foreign destination changed: %v", err)
		}
	})
}

func TestFixtureRecoveryRejectsChangedCommittedManifest(t *testing.T) {
	backend := newFixtureBackend(t)
	request := fixtureCreateRequest(t, backend)
	backend.fail = "after-manifest"
	if _, err := Execute(&Permit{fixtureOnly: true}, backend, request); err == nil {
		t.Fatal("fixture interruption did not occur")
	}
	manifest, err := backend.LoadManifest()
	if err != nil || manifest == nil {
		t.Fatal(err)
	}
	manifest.LastAppliedSource = "codex"
	data, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := backend.atomicFixtureWrite("manifest.json", data); err != nil {
		t.Fatal(err)
	}
	if _, err := Recover(&Permit{fixtureOnly: true}, backend, request); err == nil || !strings.Contains(err.Error(), "journal-bound") {
		t.Fatalf("changed manifest accepted: %v", err)
	}
	if pending, err := backend.LoadJournal(); err != nil || pending == nil {
		t.Fatalf("journal cleared after manifest drift: %+v %v", pending, err)
	}
}

func TestFixtureRecoveryAfterManifestPublication(t *testing.T) {
	backend := newFixtureBackend(t)
	request := fixtureCreateRequest(t, backend)
	backend.fail = "after-manifest"
	if _, err := Execute(&Permit{fixtureOnly: true}, backend, request); err == nil {
		t.Fatal("fixture interruption did not occur")
	}
	result, err := Recover(&Permit{fixtureOnly: true}, backend, request)
	if err != nil || result.Status != "recovered_committed" {
		t.Fatalf("recovery %+v: %v", result, err)
	}
	if pending, err := backend.LoadJournal(); err != nil || pending != nil {
		t.Fatalf("pending %+v: %v", pending, err)
	}
}
