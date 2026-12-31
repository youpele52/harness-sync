package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOfflineImportKeepsDroidOriginOnlyAtOriginalRoot(t *testing.T) {
	base := syntheticHome(t)
	original := filepath.Join(base, ".factory/droids/sample.md")
	const body = "---\nname: sample\ndescription: Check\n---\nPrompt\n"
	writeFile(t, original, body)
	if err := os.MkdirAll(filepath.Dir(ompAgentPath(base, "sample")), 0700); err != nil {
		t.Fatal(err)
	}
	setSource(t, "omp")
	runSync(t, 0, "--import-from", "droid")
	r := runSync(t, 0, "--target", "droid", "--dry-run")
	if len(r.Operations) != 0 || mentions(r.Warnings, "sample", "withheld") || !mentions(r.Warnings, "preserved original droid item: sample") || readFile(t, original) != body {
		t.Fatal(r)
	}
	other := runSync(t, 3, "--target-root-for", "droid="+filepath.Join(base, "other"), "--dry-run")
	if !mentions(other.Warnings, "sample", "withheld") {
		t.Fatal(other)
	}
}

func TestOfflineDisabledOnlyWithoutTarget(t *testing.T) {
	base := syntheticHome(t)
	writeFile(t, filepath.Join(base, ".factory/skills/hidden/SKILL.md"), "---\nname: hidden\ndescription: Example\n---\nBody\n")
	writeFile(t, filepath.Join(base, ".factory/settings.json"), `{"disabledSkills":["hidden"]}`)
	r := runSync(t, 3, "--source", "droid", "--dry-run")
	if !mentions(r.Warnings, "hidden", "disabled in Droid") {
		t.Fatal(r)
	}
}

func TestOfflineWarnsAboutSharedExcludedSkill(t *testing.T) {
	base := syntheticHome(t)
	writeFile(t, filepath.Join(base, ".config/opencode/skills/hidden/SKILL.md"), "---\nname: hidden\ndescription: Example\n---\nbrowser_click\n")
	shared := filepath.Join(base, ".agents/skills/hidden")
	writeFile(t, filepath.Join(shared, "SKILL.md"), "unmanaged")
	r := runSync(t, 0, "--source", "opencode", "--target", "droid", "--target", "kiro", "--dry-run")
	for _, name := range []string{"Factory Droid", "Kiro CLI"} {
		if !mentions(r.Warnings, name, "independently discover", shared) {
			t.Fatal(r)
		}
	}
}

func TestKiroAliasConflictNamesActualDestination(t *testing.T) {
	base := syntheticHome(t)
	claudeAgent(t, base, "alpha", "Prompt")
	claudeAgent(t, base, "review", "Prompt")
	dir := filepath.Join(base, ".kiro/agents")
	alias := filepath.Join(dir, "alias.json")
	writeFile(t, alias, `{"name":"review","prompt":"sensitive"}`)
	r := runSync(t, 3, "--source", "claude-code", "--target", "kiro")
	if len(r.Conflicts) != 1 || r.Conflicts[0].Destination != alias || !strings.Contains(r.Conflicts[0].Reason, filepath.Join(dir, "review.md")) || strings.Contains(r.Conflicts[0].Reason, "sensitive") {
		t.Fatal(r)
	}
}
