package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
)

func TestOfflineClaudeWithholdsFencedCommands(t *testing.T) {
	base := syntheticHome(t)
	dir := filepath.Join(base, ".factory/skills")
	writeFile(t, filepath.Join(dir, "dynamic/SKILL.md"), "---\nname: dynamic\ndescription: Dynamic\n---\n```!\nnever-run\n```\n")
	writeFile(t, filepath.Join(dir, "plain/SKILL.md"), "---\nname: plain\ndescription: Plain\n---\n```sh\nexample\n```\n")
	r := runSync(t, 0, "--source", "droid", "--target", "claude-code")
	if len(r.Completed) != 1 || !mentions(r.Warnings, "dynamic", "command substitution") {
		t.Fatal(r)
	}
	readFile(t, filepath.Join(base, ".claude/skills/plain/SKILL.md"))
}

func TestOfflineUnresolvedDroidLedgerOnlyWithholdsSkills(t *testing.T) {
	base := syntheticHome(t)
	root := filepath.Join(base, ".factory")
	writeFile(t, filepath.Join(root, "settings.json"), `{"disabledSkills":null}`)
	writeFile(t, filepath.Join(root, "skills/hidden/SKILL.md"), "---\nname: hidden\ndescription: Hidden\n---\nBody\n")
	writeFile(t, ompAgentPath(base, "own"), "---\nname: own\ndescription: Mine\n---\nOwn\n")
	setSource(t, "omp")
	r := runSync(t, 3, "--import-from", "droid")
	if !mentions(r.Warnings, "hidden", "disabledSkills") || len(r.Completed) != 0 {
		t.Fatal(r)
	}
	writeFile(t, filepath.Join(root, "droids/sample.md"), "---\nname: sample\ndescription: Test\n---\nPrompt\n")
	r = runSync(t, 0, "--import-from", "droid")
	if len(r.Completed) != 1 || !mentions(r.Warnings, "hidden", "disabledSkills") {
		t.Fatal(r)
	}
	readFile(t, ompAgentPath(base, "sample"))
	if err := os.Rename(filepath.Join(root, "skills/hidden"), filepath.Join(base, "hidden")); err != nil {
		t.Fatal(err)
	}
	r = runSync(t, 0, "--state-dir", filepath.Join(base, "fresh"), "--source", "droid", "--target-root-for", "omp="+filepath.Join(base, "other"))
	if len(r.Completed) != 1 {
		t.Fatal(r)
	}
}

func TestOfflineImportSkipsUnsafeAssets(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("requires symlink support")
	}
	base := syntheticHome(t)
	writeFile(t, filepath.Join(base, ".kiro/skills/own/SKILL.md"), "---\nname: own\ndescription: Mine\n---\nOwn\n")
	setSource(t, "kiro")
	claudeSkill(t, base, "plain", "Body")
	bad := claudeSkill(t, base, "unsafe", "[example](assets/link)")
	writeFile(t, filepath.Join(bad, "assets/file"), "asset")
	if err := os.Symlink("file", filepath.Join(bad, "assets/link")); err != nil {
		t.Fatal(err)
	}
	d := readDiagnostic(t, 0, "validate", "--source", "claude-code", "--target", "kiro")
	if d.Skills != 1 {
		t.Fatal(d)
	}
	r := runSync(t, 0, "--import-from", "claude-code")
	if len(r.Completed) != 1 || !mentions(r.Warnings, "unsafe", "withheld") {
		t.Fatal(r)
	}
	readFile(t, filepath.Join(base, ".kiro/skills/plain/SKILL.md"))
}

func TestOfflineInspectionPreservesWithheldCopy(t *testing.T) {
	base := syntheticHome(t)
	source := filepath.Join(base, ".config/opencode")
	target := filepath.Join(base, ".factory")
	writeFile(t, filepath.Join(source, "skills/plain/SKILL.md"), "---\nname: plain\ndescription: Plain\n---\nBody\n")
	runSync(t, 0, "--source", "opencode", "--target", "droid")
	writeFile(t, filepath.Join(source, "skills/example/SKILL.md"), "---\nname: example\ndescription: Example\ndisable-model-invocation: true\n---\nBody\n")
	runSync(t, 3, "--source", "opencode", "--target", "droid", "--prune")
	status := offlineView(t, 0, "opencode", "droid", target, "--status", "--prune")
	if status.TargetInspection.PruneEffective || !mentions(status.TargetInspection.Warnings, "--prune is ignored") {
		t.Fatal(status)
	}
	var out, stderr bytes.Buffer
	args := []string{"--dry-run", "--source-root", source, "--state-dir", filepath.Dir(syncStatePath(t)), "--inspect-target", "droid", "--target-root", target, "--report"}
	if code := Run(args, &out, &stderr); code != 0 {
		t.Fatalf("exit %d: %s %s", code, &out, &stderr)
	}
	var report preview
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	got := report.TargetInspection
	if got == nil || len(got.StaleRecords) != 0 || got.SkillSnapshot == nil || got.SkillSnapshot.Count != 1 || len(got.Skipped) != 1 || got.Skipped[0].Name != "example" {
		t.Fatalf("inspection: %+v", got)
	}
	if !slices.Contains(got.Intents.Unchanged, filepath.Join(target, "skills/plain")) {
		t.Fatalf("owned skill copy not recognized: %+v", got.Intents)
	}
}
