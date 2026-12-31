package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func offlineSkillOperation(t *testing.T, dir string, args ...string) {
	t.Helper()
	var out bytes.Buffer
	if code := skillCommand(append(args, "--yes", "--state-dir", dir), &out, &out, nil); code != 0 {
		t.Fatalf("%v: exit %d: %s", args, code, &out)
	}
}

func TestSkillOfflineInstallExplicitAndMaintainRegisteredCopies(t *testing.T) {
	home := syntheticHome(t)
	dir := filepath.Join(home, "state")
	for _, launcher := range []string{"claude", "droid", "kiro-cli"} {
		mockLauncher(t, home, launcher)
	}
	kiro := filepath.Join(home, "other-kiro")
	t.Setenv("KIRO_HOME", kiro)
	paths := map[string]string{
		"kiro":  filepath.Join(kiro, "skills", "harness-sync"),
		"droid": filepath.Join(home, ".factory", "skills", "harness-sync"),
	}
	offlineSkillOperation(t, dir, "install", "--all")
	for name, path := range paths {
		if _, err := os.Lstat(path); !os.IsNotExist(err) {
			t.Fatalf("--all installed %s: %v", name, err)
		}
		offlineSkillOperation(t, dir, "install", "--target", name)
	}
	regs, err := loadSkillRegistrations(dir)
	if err != nil {
		t.Fatal(err)
	}
	for name, path := range paths {
		entry := findSkillRegistration(regs, path)
		if entry == nil || !slices.Equal(entry.Consumers, []string{name}) {
			t.Fatalf("%s: %+v", name, entry)
		}
		entry.Bundle = "older-bundle"
	}
	if err := saveSkillRegistrations(dir, regs); err != nil {
		t.Fatal(err)
	}
	t.Setenv("KIRO_HOME", "invalid") // Maintenance uses the receipt, not discovery.
	offlineSkillOperation(t, dir, "update", "--all")
	regs, err = loadSkillRegistrations(dir)
	if err != nil {
		t.Fatal(err)
	}
	for name, path := range paths {
		entry := findSkillRegistration(regs, path)
		if entry == nil || entry.Bundle == "older-bundle" || verifySkillRegistration(path, *entry) != nil {
			t.Fatalf("%s not refreshed: %+v", name, entry)
		}
	}
	if err := os.RemoveAll(paths["kiro"]); err != nil {
		t.Fatal(err)
	}
	edit := filepath.Join(paths["droid"], "local.md")
	writeFile(t, edit, "local edit")
	offlineSkillOperation(t, dir, "update")
	offlineSkillOperation(t, dir, "uninstall", "--all")
	if _, err := os.Lstat(paths["kiro"]); !os.IsNotExist(err) {
		t.Fatal("recreated deleted copy", err)
	}
	if data, err := os.ReadFile(edit); err != nil || string(data) != "local edit" {
		t.Fatal("lost local edit", err)
	}
}

func TestSkillOfflineDroidDisablePreservesRegisteredCopy(t *testing.T) {
	home := syntheticHome(t)
	dir := filepath.Join(home, "state")
	settings := filepath.Join(home, ".factory", "settings.json")
	path := filepath.Join(home, ".factory", "skills", "harness-sync")
	const disabled = `{"disabledSkills":["harness-sync"]}`
	writeFile(t, settings, disabled)
	var out bytes.Buffer
	if code := skillCommand([]string{"install", "--target", "droid", "--dry-run", "--state-dir", dir}, &out, &out, nil); code != 3 || !bytes.Contains(out.Bytes(), []byte("disabled")) {
		t.Fatal(code, &out)
	}
	writeFile(t, settings, `{}`)
	offlineSkillOperation(t, dir, "install", "--target", "droid")
	regs, err := loadSkillRegistrations(dir)
	if err != nil || len(regs.Entries) != 1 {
		t.Fatal(regs, err)
	}
	regs.Entries[0].Bundle = "previous"
	if err := saveSkillRegistrations(dir, regs); err != nil {
		t.Fatal(err)
	}
	writeFile(t, settings, disabled)
	offlineSkillOperation(t, dir, "update")
	current, err := loadSkillRegistrations(dir)
	if err != nil || len(current.Entries) != 1 || current.Entries[0].Bundle != "previous" || verifySkillRegistration(path, regs.Entries[0]) != nil {
		t.Fatal("disabled registration refreshed", current, err)
	}
	writeFile(t, settings, `{`)
	offlineSkillOperation(t, dir, "uninstall")
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Fatal("unreadable settings blocked uninstall", err)
	}
}

func TestSkillOfflineSharedRegistration(t *testing.T) {
	home := syntheticHome(t)
	dir := filepath.Join(home, "state")
	root := filepath.Join(home, ".factory")
	path := filepath.Join(root, "skills", "harness-sync")
	t.Setenv("KIRO_AGENT_CONFIG_DIR", "ambiguous")
	offlineSkillOperation(t, dir, "install", "--target", "droid")
	offlineSkillOperation(t, dir, "install", "--target", "kiro", "--target-root", root)
	offlineSkillOperation(t, dir, "uninstall", "--target", "droid")
	regs, err := loadSkillRegistrations(dir)
	if err != nil || len(regs.Entries) != 1 || !slices.Equal(regs.Entries[0].Consumers, []string{"kiro"}) || verifySkillRegistration(path, regs.Entries[0]) != nil {
		t.Fatal("shared copy lost", regs, err)
	}
	offlineSkillOperation(t, dir, "uninstall")
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Fatal("bulk uninstall left a registered copy", err)
	}
}
