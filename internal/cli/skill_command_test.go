package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"harness-sync/internal/prompt"
	"harness-sync/internal/skillcopy"
)

type approveSkillUI struct{ approve bool }

func (ui approveSkillUI) Choose(string, []prompt.Choice, int) (int, error) { return 0, nil }

func (ui approveSkillUI) Confirm(string) (bool, error) { return ui.approve, nil }

func TestSkillPrintsGuideByDefaultAndRejectsUnknownSubcommand(t *testing.T) {
	var out, stderr bytes.Buffer
	if code := skillCommand(nil, &out, &stderr, nil); code != 0 || !strings.Contains(out.String(), "# Operating harness-sync") {
		t.Fatalf("bare skill: code=%d output=%q error=%q", code, out.String(), stderr.String())
	}
	out.Reset()
	stderr.Reset()
	if code := skillCommand([]string{"not-a-command"}, &out, &stderr, nil); code != 2 || !strings.Contains(stderr.String(), "unknown skill subcommand") {
		t.Fatalf("unknown subcommand: code=%d output=%q error=%q", code, out.String(), stderr.String())
	}
}

func TestSkillInstallRegistersAndUninstallRemovesOnlyUnchangedCopy(t *testing.T) {
	base := syntheticHome(t)
	stateDir := filepath.Join(base, "state")
	args := []string{"install", "--target", "opencode", "--state-dir", stateDir}
	var out, stderr bytes.Buffer
	if code := skillCommand(append([]string{"install"}, args[1:]...), &out, &stderr, approveSkillUI{true}); code != 0 {
		t.Fatalf("install failed (%d): %s", code, stderr.String())
	}
	path := filepath.Join(base, ".config", "opencode", "skills", "harness-sync")
	if _, err := os.Stat(filepath.Join(path, "SKILL.md")); err != nil {
		t.Fatal(err)
	}
	registered, err := loadSkillRegistrations(stateDir)
	if err != nil || len(registered.Entries) != 1 || registered.Entries[0].Path != path {
		t.Fatalf("registrations = %+v, %v", registered, err)
	}
	if code := skillCommand([]string{"uninstall", "--target", "opencode", "--state-dir", stateDir}, &out, &stderr, approveSkillUI{true}); code != 0 {
		t.Fatalf("uninstall failed (%d): %s", code, stderr.String())
	}
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Fatalf("skill copy still exists: %v", err)
	}
}

func TestSkillUninstallPreservesModifiedRegistration(t *testing.T) {
	base := syntheticHome(t)
	stateDir := filepath.Join(base, "state")
	var out, stderr bytes.Buffer
	if code := skillCommand([]string{"install", "--target", "opencode", "--state-dir", stateDir}, &out, &stderr, approveSkillUI{true}); code != 0 {
		t.Fatalf("install failed (%d): %s", code, stderr.String())
	}
	path := filepath.Join(base, ".config", "opencode", "skills", "harness-sync")
	if err := os.WriteFile(filepath.Join(path, "local.md"), []byte("user edit"), 0600); err != nil {
		t.Fatal(err)
	}
	if code := skillCommand([]string{"uninstall", "--target", "opencode", "--state-dir", stateDir}, &out, &stderr, approveSkillUI{true}); code != 0 {
		t.Fatalf("uninstall failed (%d): %s", code, stderr.String())
	}
	if _, err := os.Stat(filepath.Join(path, "local.md")); err != nil {
		t.Fatalf("modified tree was not preserved: %v", err)
	}
}

func TestSkillUpdateRefreshesOnlyRegisteredUnmodifiedCopy(t *testing.T) {
	base := syntheticHome(t)
	stateDir := filepath.Join(base, "state")
	var out, stderr bytes.Buffer
	if code := skillCommand([]string{"install", "--target", "opencode", "--state-dir", stateDir}, &out, &stderr, approveSkillUI{true}); code != 0 {
		t.Fatalf("install failed (%d): %s", code, stderr.String())
	}
	registrations, err := loadSkillRegistrations(stateDir)
	if err != nil {
		t.Fatal(err)
	}
	registrations.Entries[0].Bundle = "previous-bundle"
	if err := saveSkillRegistrations(stateDir, registrations); err != nil {
		t.Fatal(err)
	}
	if code := skillCommand([]string{"update", "--yes", "--state-dir", stateDir}, &out, &stderr, nil); code != 0 {
		t.Fatalf("update failed (%d): %s", code, stderr.String())
	}
	updated, err := loadSkillRegistrations(stateDir)
	if err != nil || len(updated.Entries) != 1 || updated.Entries[0].Bundle == "previous-bundle" {
		t.Fatalf("bundle receipt was not refreshed: %+v, %v", updated, err)
	}
}

func TestSkillRollbackPreservesEditsMadeAfterInstall(t *testing.T) {
	base := t.TempDir()
	path := filepath.Join(base, "harness-sync")
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(path, "SKILL.md"), []byte("staged"), 0600); err != nil {
		t.Fatal(err)
	}
	digest, err := skillcopy.Digest(path)
	if err != nil {
		t.Fatal(err)
	}
	tx := &skillChangeTransaction{}
	tx.add(path, digest, "", "")
	if err := os.WriteFile(filepath.Join(path, "local.md"), []byte("user edit"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := tx.Rollback(); err == nil {
		t.Fatal("rollback removed a modified tree")
	}
	if data, err := os.ReadFile(filepath.Join(path, "local.md")); err != nil || string(data) != "user edit" {
		t.Fatalf("local edit lost: %q, %v", data, err)
	}
}

func TestSkillInstallRollsBackWhenReceiptCannotBeSaved(t *testing.T) {
	base := syntheticHome(t)
	stateDir := filepath.Join(base, "state")
	if err := os.Mkdir(stateDir, 0700); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(stateDir, "skill-registrations.json.tmp")
	if err := os.WriteFile(marker, []byte("owned by another process"), 0600); err != nil {
		t.Fatal(err)
	}
	var out, stderr bytes.Buffer
	code := skillCommand([]string{"install", "--target", "opencode", "--yes", "--state-dir", stateDir}, &out, &stderr, nil)
	if code == 0 {
		t.Fatal("install succeeded despite receipt save failure")
	}
	path := filepath.Join(base, ".config", "opencode", "skills", "harness-sync")
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Fatalf("bundle mutation was not rolled back: %v", err)
	}
	if data, err := os.ReadFile(marker); err != nil || string(data) != "owned by another process" {
		t.Fatalf("receipt temp was overwritten: %q, %v", data, err)
	}
}

func TestSkillMachineErrorsAreJSON(t *testing.T) {
	base := syntheticHome(t)
	var out, stderr bytes.Buffer
	code := skillCommand([]string{"install", "--target", "unsupported", "--json", "--yes", "--state-dir", filepath.Join(base, "state")}, &out, &stderr, nil)
	if code != 3 || out.Len() != 0 || !strings.Contains(stderr.String(), `"error"`) {
		t.Fatalf("machine error was not JSON: code=%d stdout=%q stderr=%q", code, out.String(), stderr.String())
	}
}
