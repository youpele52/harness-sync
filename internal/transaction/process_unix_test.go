//go:build darwin || linux

package transaction

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

type fixtureProcessSpec struct {
	Base       string
	StatePath  string
	TargetRoot string
	Payloads   map[string][]byte
	Request    Request
	Crash      string
}

func TestTransactionCrashHelper(t *testing.T) {
	specPath := os.Getenv("HARNESS_SYNC_FIXTURE_SPEC")
	if specPath == "" {
		t.Skip("fixture subprocess only")
	}
	info, err := os.Lstat(specPath)
	if err != nil || !info.Mode().IsRegular() || filepath.Base(specPath) != "fixture-process.json" {
		t.Fatal("invalid fixture process specification")
	}
	data, err := os.ReadFile(specPath)
	if err != nil {
		t.Fatal(err)
	}
	var spec fixtureProcessSpec
	if err := json.Unmarshal(data, &spec); err != nil {
		t.Fatal(err)
	}
	tempRelative, err := filepath.Rel(os.TempDir(), spec.Base)
	if err != nil || tempRelative == "." || tempRelative == ".." || strings.HasPrefix(tempRelative, ".."+string(filepath.Separator)) || filepath.Dir(specPath) != spec.Base || spec.StatePath != filepath.Join(spec.Base, "state") || spec.TargetRoot != filepath.Join(spec.Base, "target") || spec.Request.Input.SourceRoot != filepath.Join(spec.Base, "source") {
		t.Fatal("fixture paths are outside the isolated temporary directory")
	}
	for _, directory := range []string{spec.Base, spec.StatePath, spec.TargetRoot, spec.Request.Input.SourceRoot} {
		info, err := os.Lstat(directory)
		if err != nil || !info.IsDir() {
			t.Fatal("fixture directories must be real directories")
		}
	}
	root, err := os.OpenRoot(spec.StatePath)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	backend := &fixtureBackend{t: t, base: spec.Base, statePath: spec.StatePath, targetRoot: spec.TargetRoot, stateRoot: root, payloads: spec.Payloads, crash: spec.Crash}
	if _, err := Execute(&Permit{fixtureOnly: true}, backend, spec.Request); err != nil {
		t.Fatal(err)
	}
	t.Fatal("expected fixture process interruption")
}

func TestFixtureProcessInterruptionRecovery(t *testing.T) {
	for _, crash := range []string{"after-stage", "after-publish", "after-manifest"} {
		t.Run(crash, func(t *testing.T) {
			backend := newFixtureBackend(t)
			request := fixtureCreateRequest(t, backend)
			spec := fixtureProcessSpec{Base: backend.base, StatePath: backend.statePath, TargetRoot: backend.targetRoot, Payloads: backend.payloads, Request: request, Crash: crash}
			data, err := json.Marshal(spec)
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(backend.base, "fixture-process.json")
			if err := os.WriteFile(path, data, 0600); err != nil {
				t.Fatal(err)
			}
			command := exec.Command(os.Args[0], "-test.run=^TestTransactionCrashHelper$")
			command.Env = append(os.Environ(), "HARNESS_SYNC_FIXTURE_SPEC="+path)
			output, err := command.CombinedOutput()
			if exit, ok := err.(*exec.ExitError); !ok || exit.ExitCode() != 42 {
				t.Fatalf("child exit %v: %s", err, output)
			}
			result, err := Recover(&Permit{fixtureOnly: true}, backend, request)
			if crash == "after-stage" {
				if err == nil || !strings.Contains(err.Error(), "recovery conflict") {
					t.Fatalf("unproven stage accepted: %+v %v", result, err)
				}
				return
			}
			if err != nil || (crash == "after-publish" && result.Status != "recovered") || (crash == "after-manifest" && result.Status != "recovered_committed") {
				t.Fatalf("recovery %+v: %v", result, err)
			}
		})
	}
}
