package cli

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func setSource(t *testing.T, name string) {
	t.Helper()
	a := answers{t: t}
	a.run(0, "source", "set", name)
}

func syncStatePath(t *testing.T) string {
	t.Helper()
	dir, err := preferenceDir("")
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Join(dir, "manifest.json")
}

func ompAgentPath(base, name string) string {
	return filepath.Join(base, ".omp", "agent", "agents", name+".md")
}

func TestSyncOmpImportKeepsTheOriginal(t *testing.T) {
	base := syntheticHome(t)
	original := ompAgentPath(base, "reviewer")
	const text = "---\nname: reviewer\ndescription: Mine\n---\nHand written\n"
	writeFile(t, original, text)
	claudeAgent(t, base, "lead", "Ask @reviewer.")
	setSource(t, "claude-code")
	runSync(t, 0, "--import-from", "omp")
	readFile(t, filepath.Join(base, ".claude", "agents", "reviewer.md"))
	got := runSync(t, 0, "--target", "omp")
	if len(got.AgentRenames) != 0 || !slices.Contains(got.Warnings, "preserved original omp item: reviewer") || strings.Contains(strings.Join(got.Warnings, " "), "still mentions") {
		t.Fatalf("%+v", got)
	}
	if readFile(t, original) != text || !slices.Equal(ompFiles(t, base), []string{"lead", "reviewer"}) {
		t.Fatal(ompFiles(t, base))
	}
}

func TestSyncOmpImportRenameStaysInsideOmp(t *testing.T) {
	base := syntheticHome(t)
	claudeAgent(t, base, "reviewer", "First")
	writeFile(t, ompAgentPath(base, "local"), "---\nname: local\ndescription: Local\n---\nBody\n")
	setSource(t, "omp")
	got := runSync(t, 0, "--import-from", "claude-code")
	if len(got.AgentRenames) != 1 || got.AgentRenames[0].Name != "reviewer-custom" {
		t.Fatalf("%+v", got)
	}
	custom := ompAgentPath(base, "reviewer-custom")
	if text := readFile(t, custom); strings.Contains(text, "harness-sync:managed") || !strings.Contains(text, `name: "reviewer-custom"`) {
		t.Fatal(text)
	}
	if manifest := readFile(t, syncStatePath(t)); !strings.Contains(manifest, `"original_name"`) {
		t.Fatal(manifest)
	}
	if got = runSync(t, 0, "--import-from", "claude-code"); len(got.Completed) != 0 {
		t.Fatalf("repeat import wrote: %+v", got)
	}
	claudeAgent(t, base, "reviewer", "Second")
	runSync(t, 0, "--import-from", "claude-code")
	if !strings.Contains(readFile(t, custom), "Second") {
		t.Fatal("import not refreshed")
	}

	// omp is now the source. Claude keeps its original; Codex gets the old name.
	args := []string{"--target", "claude-code", "--target", "codex"}
	got = runSync(t, 0, args...)
	if len(got.AgentRenames) != 1 || got.AgentRenames[0].Target != "codex" || got.AgentRenames[0].Name != "reviewer" || got.AgentRenames[0].Reason != "original_name" {
		t.Fatalf("%+v", got)
	}
	readFile(t, filepath.Join(base, ".codex", "agents", "reviewer.toml"))
	if strings.Contains(readFile(t, filepath.Join(base, ".claude", "agents", "reviewer.md")), "harness-sync:managed") {
		t.Fatal("sent back to its origin")
	}
	if _, err := os.Stat(filepath.Join(base, ".claude", "agents", "reviewer-custom.md")); !os.IsNotExist(err) {
		t.Fatal("duplicate in Claude Code")
	}
	if got = runSync(t, 0, append(args, "--status")...); got.Status != "clean" {
		t.Fatalf("%+v", got)
	}
	claudeAgent(t, base, "unrelated", "x")
	if text := runText(t, 0, append(args, "--verbose")...); !strings.Contains(text, "keeps its original name `reviewer` in codex") {
		t.Fatal(text)
	}

	// Another omp agent owns the plain name, so the import keeps its new one.
	writeFile(t, ompAgentPath(base, "reviewer"), "---\nname: reviewer\ndescription: Mine\n---\nMine\n")
	runSync(t, 0, "--target", "cursor")
	for name, want := range map[string]string{"reviewer": "Mine", "reviewer-custom": "Second"} {
		if text := readFile(t, filepath.Join(base, ".cursor", "agents", name+".md")); !strings.Contains(text, want) {
			t.Fatalf("%s: %s", name, text)
		}
	}
}

func TestSyncOmpImportRefusesUnrelatedAndSwappedNames(t *testing.T) {
	base := syntheticHome(t)
	reviewer := claudeAgent(t, base, "reviewer", "Remote")
	custom := ompAgentPath(base, "reviewer-custom")
	const mine = "---\nname: reviewer-custom\ndescription: Mine\n---\nMine\n"
	writeFile(t, custom, mine)
	setSource(t, "omp")
	runSync(t, 3, "--import-from", "claude-code")
	if readFile(t, custom) != mine {
		t.Fatal("overwritten")
	}
	if err := os.Remove(custom); err != nil {
		t.Fatal(err)
	}
	runSync(t, 0, "--import-from", "claude-code")
	imported := readFile(t, custom)

	// A real reviewer-custom would now claim the same file.
	if err := os.Remove(reviewer); err != nil {
		t.Fatal(err)
	}
	claudeAgent(t, base, "reviewer-custom", "Different agent")
	if got := runSync(t, 3, "--import-from", "claude-code"); !strings.Contains(strings.Join(got.Errors, " "), "another import already owns "+custom+": it holds `reviewer`, imported earlier from claude-code; rename `reviewer-custom` in claude-code, then import again") {
		t.Fatalf("%+v", got)
	}
	if readFile(t, custom) != imported {
		t.Fatal("two imports swapped content")
	}
}
