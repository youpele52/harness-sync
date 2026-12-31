package cli

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestOfflineRenamePreservesLiveSkillLink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("skills are copied on Windows")
	}
	base := syntheticHome(t)
	root := filepath.Join(base, "shared-target")
	source := claudeSkill(t, base, "debug", "First")
	runSync(t, 0, "--source", "claude-code", "--target-root-for", "omp="+root)
	link := filepath.Join(root, "skills", "debug")
	writeFile(t, filepath.Join(base, ".kiro/skills/debug/SKILL.md"), "---\nname: debug\ndescription: Check\n---\nAnother skill\n")
	r := runSync(t, 3, "--source", "kiro", "--switch-source", "--target-root-for", "claude-code="+root)
	if r.Status != "conflict" || r.Backup != "" || len(r.Conflicts) != 1 || r.Conflicts[0].Destination != link {
		t.Fatal(r)
	}
	if got, err := os.Readlink(link); err != nil || got != source {
		t.Fatal("live skill link changed", got, err)
	}
	if _, err := os.Lstat(link + "-custom"); !os.IsNotExist(err) {
		t.Fatal("renamed copy published despite conflict", err)
	}
}

func TestOfflineWithheldImportKeepsRestoredName(t *testing.T) {
	base := syntheticHome(t)
	claudeAgent(t, base, "own", "Own")
	setSource(t, "claude-code")
	writeFile(t, filepath.Join(base, ".kiro/skills/verify/SKILL.md"), "---\nname: verify\ndescription: Check\n---\nOriginal\n")
	runSync(t, 0, "--import-from", "kiro")
	root := filepath.Join(base, "other-kiro")
	args := []string{"--target-root-for", "kiro=" + root}
	runSync(t, 0, args...)
	output := filepath.Join(root, "skills", "verify")
	before := readFile(t, filepath.Join(output, "SKILL.md"))
	writeFile(t, filepath.Join(base, ".claude/skills/verify-custom/SKILL.md"), "---\nname: verify-custom\ndescription: Check\ndisable-model-invocation: true\n---\nRestricted\n")
	claudeSkill(t, base, "verify", "Different")
	checkProtectedAlias(t, "claude-code", "kiro", root, output)
	r := runSync(t, 3, args...)
	if r.Status != "conflict" || r.Backup != "" || len(r.Conflicts) != 1 || r.Conflicts[0].Destination != output {
		t.Fatal(r)
	}
	if readFile(t, filepath.Join(output, "SKILL.md")) != before {
		t.Fatal("reassigned withheld import's restored name")
	}
}
