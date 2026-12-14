package bootstrap

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"harness-sync/internal/securefs"
)

type fakeRunner struct {
	calls         [][]string
	listed        bool
	listOutput    string
	installCode   int
	doctorCode    int
	onInstall     func(string)
	beforeCommand func()
}

func (fake *fakeRunner) run(root string, args ...string) (commandResult, error) {
	fake.calls = append(fake.calls, append([]string{root}, args...))
	if fake.beforeCommand != nil {
		fake.beforeCommand()
	}
	switch args[0] {
	case "list":
		if fake.listed {
			return commandResult{stdout: fake.listOutput}, nil
		}
		return commandResult{}, nil
	case "install":
		if fake.installCode == 0 {
			fake.listed = true
			if fake.onInstall != nil {
				fake.onInstall(root)
			}
		}
		return commandResult{code: fake.installCode, stderr: "install failed"}, nil
	case "--no-session":
		return commandResult{code: fake.doctorCode, stderr: "doctor failed"}, nil
	default:
		return commandResult{code: 2}, nil
	}
}

func makeRoots(t *testing.T) (string, string) {
	t.Helper()
	base := t.TempDir()
	root := filepath.Join(base, "pi", "agent")
	backup := filepath.Join(base, "state", "backup")
	if err := os.MkdirAll(root, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(backup), 0700); err != nil {
		t.Fatal(err)
	}
	if err := securefs.MkdirPrivate(backup); err != nil {
		t.Fatal(err)
	}
	return root, backup
}

func TestPiInstallsPinnedPackageAfterBackingUpAndPreservesSettings(t *testing.T) {
	root, backup := makeRoots(t)
	original := []byte("{\n  \"skills\": [\"~/custom-skills\"],\n  \"packages\": [\"npm:keep-me@1\"],\n  \"theme\": \"dark\"\n}\n")
	settings := filepath.Join(root, "settings.json")
	if err := os.WriteFile(settings, original, 0600); err != nil {
		t.Fatal(err)
	}
	fake := &fakeRunner{}
	fake.listOutput = "npm:pi-subagents@0.65.0\n"
	fake.onInstall = func(root string) {
		updated := `{"skills":["~/custom-skills"],"packages":["npm:keep-me@1","npm:pi-subagents@0.65.0"],"theme":"dark"}`
		if err := os.WriteFile(filepath.Join(root, "settings.json"), []byte(updated), 0600); err != nil {
			t.Error(err)
		}
	}
	fake.beforeCommand = func() {
		backups, err := filepath.Glob(filepath.Join(backup, "pi-settings-*.json"))
		if err != nil || len(backups) != 1 {
			t.Fatalf("settings backup must exist before Pi command: backups=%v err=%v", backups, err)
		}
		content, err := os.ReadFile(backups[0])
		if err != nil || !reflect.DeepEqual(content, original) {
			t.Fatalf("backup content = %q, err=%v", content, err)
		}
	}

	result, err := pi(root, backup, fake)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result, "Verified "+piPackage) || !strings.Contains(result, backup) {
		t.Fatalf("result: %s", result)
	}
	if len(fake.calls) != 4 || fake.calls[0][1] != "list" || fake.calls[1][1] != "install" || fake.calls[1][2] != piPackage || fake.calls[2][1] != "list" || fake.calls[3][1] != "--no-session" {
		t.Fatalf("unexpected Pi command sequence: %#v", fake.calls)
	}
}

func TestPiSkipsInstallWhenExactPinIsPresent(t *testing.T) {
	root, backup := makeRoots(t)
	fake := &fakeRunner{listed: true, listOutput: "- " + piPackage + " (installed)\n"}
	if _, err := pi(root, backup, fake); err != nil {
		t.Fatal(err)
	}
	expectedDoctor := []string{root, "--no-session", "--offline", "--mode", "json", "-p", "/subagents-doctor"}
	if len(fake.calls) != 3 || fake.calls[0][1] != "list" || fake.calls[1][1] != "list" || !reflect.DeepEqual(fake.calls[2], expectedDoctor) {
		t.Fatalf("unexpected commands: %#v", fake.calls)
	}
}

func TestPiDoesNotAcceptAnotherPackageVersionAsPinned(t *testing.T) {
	root, backup := makeRoots(t)
	fake := &fakeRunner{listed: true, listOutput: "npm:pi-subagents@0.64.0\n"}
	fake.onInstall = func(string) { fake.listOutput = piPackage + "\n" }
	if _, err := pi(root, backup, fake); err != nil {
		t.Fatal(err)
	}
	if len(fake.calls) != 4 || fake.calls[1][1] != "install" || fake.calls[1][2] != piPackage {
		t.Fatalf("wrong version was not replaced by pinned package: %#v", fake.calls)
	}
}

func TestPiFailsWhenInstallDidNotProducePinnedPackage(t *testing.T) {
	root, backup := makeRoots(t)
	fake := &fakeRunner{}
	fake.listed = true
	fake.listOutput = "npm:pi-subagents@0.64.0\n"
	_, err := pi(root, backup, fake)
	if err == nil || !strings.Contains(err.Error(), "verification") {
		t.Fatalf("error = %v", err)
	}
	if len(fake.calls) != 3 || fake.calls[2][1] != "list" {
		t.Fatalf("doctor should not run after failed verification: %#v", fake.calls)
	}
}

func TestPiAllowsInstallerToCreateOnlyItsPackageSettings(t *testing.T) {
	root, backup := makeRoots(t)
	fake := &fakeRunner{}
	fake.onInstall = func(root string) {
		if err := os.WriteFile(filepath.Join(root, "settings.json"), []byte(`{"packages":["`+piPackage+`"]}`), 0600); err != nil {
			t.Error(err)
		}
	}
	fake.listOutput = piPackage
	if _, err := pi(root, backup, fake); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "settings.json")); err != nil {
		t.Fatal(err)
	}
	if len(fake.calls) != 4 || fake.calls[1][1] != "install" {
		t.Fatalf("unexpected commands: %#v", fake.calls)
	}
}

func TestPiRejectsUnrelatedSettingsChangesBeforeDoctor(t *testing.T) {
	root, backup := makeRoots(t)
	settings := filepath.Join(root, "settings.json")
	if err := os.WriteFile(settings, []byte(`{"skills":["keep"],"packages":["npm:keep-me"],"theme":"dark"}`), 0600); err != nil {
		t.Fatal(err)
	}
	fake := &fakeRunner{listOutput: piPackage}
	fake.onInstall = func(root string) {
		if err := os.WriteFile(filepath.Join(root, "settings.json"), []byte(`{"skills":["changed"],"packages":["npm:keep-me","`+piPackage+`"],"theme":"dark"}`), 0600); err != nil {
			t.Error(err)
		}
	}
	_, err := pi(root, backup, fake)
	if err == nil || !strings.Contains(err.Error(), "unrelated Pi settings") {
		t.Fatalf("error = %v", err)
	}
	if len(fake.calls) != 3 {
		t.Fatalf("doctor must not run after settings changed: %#v", fake.calls)
	}
}

func TestPiRejectsUnrelatedPackageChanges(t *testing.T) {
	root, backup := makeRoots(t)
	settings := filepath.Join(root, "settings.json")
	if err := os.WriteFile(settings, []byte(`{"packages":["npm:keep-me"]}`), 0600); err != nil {
		t.Fatal(err)
	}
	fake := &fakeRunner{listOutput: piPackage}
	fake.onInstall = func(root string) {
		if err := os.WriteFile(filepath.Join(root, "settings.json"), []byte(`{"packages":["npm:unexpected","`+piPackage+`"]}`), 0600); err != nil {
			t.Error(err)
		}
	}
	_, err := pi(root, backup, fake)
	if err == nil || !strings.Contains(err.Error(), "unrelated Pi packages") {
		t.Fatalf("error = %v", err)
	}
}
