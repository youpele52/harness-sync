package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSyncMuseSkippedSkillDoesNotBlockAgentRename(t *testing.T) {
	base := syntheticHome(t)
	claudeAgent(t, base, "a2", "Numeric")
	args := []string{"--source", "claude-code", "--target", "muse"}
	runSync(t, 0, args...)
	claudeAgent(t, base, "a-two", "Literal")
	writeFile(t, filepath.Join(base, ".claude", "skills", "broken", "SKILL.md"), "No frontmatter\n")
	got := runSync(t, 0, args...)
	dir := filepath.Join(museRoot(base), "agents")
	if !mentions(got.Warnings, "skills/broken") || !strings.Contains(readFile(t, filepath.Join(dir, "a-two.md")), "Literal") ||
		!strings.Contains(readFile(t, filepath.Join(dir, "a-two-custom.md")), "Numeric") {
		t.Fatal(got)
	}
}

func TestSyncGrokReportsClaudeAliasOfSkippedAgent(t *testing.T) {
	base := syntheticHome(t)
	writeFile(t, filepath.Join(museRoot(base), "agents", "general-purpose.md"), "---\nname: general-purpose\ndescription: Check\ntools: [read_file]\n---\nCheck\n")
	args := []string{"--source", "muse", "--target", "grok"}
	both := with(args, "--target", "claude-code")
	path := filepath.Join(base, ".claude", "agents", "general-purpose-custom.md")
	for _, flags := range [][]string{with(both, "--dry-run"), both, with(args, "--prune")} {
		got := runSync(t, 0, flags...)
		if !mentions(got.Warnings, "Grok can still load general-purpose-custom from", path) || mentions(got.Warnings, path, "--prune") {
			t.Fatal(got.Warnings)
		}
	}
}

func TestSyncGrokReportsOldAliasAfterHomeChange(t *testing.T) {
	for _, mode := range []string{"sync", "import"} {
		t.Run(mode, func(t *testing.T) {
			base := syntheticHome(t)
			source := claudeAgent(t, base, "explore", "Original")
			args := []string{"--source", "claude-code", "--target", "grok"}
			if mode == "import" {
				writeFile(t, filepath.Join(base, ".grok", "agents", "local.md"), "---\nname: local\ndescription: Local\n---\nLocal\n")
				setSource(t, "grok")
				runSync(t, 0, "--import-from", "claude-code")
				setSource(t, "claude-code")
				args = with(args, "--switch-source")
			} else {
				runSync(t, 0, args...)
			}
			path := filepath.Join(base, ".grok", "agents", "explore-custom.md")
			before := readFile(t, path)
			writeFile(t, source, "---\nname: explore\ndescription: Restricted\ntools: Read\n---\nRestricted\n")
			t.Setenv("GROK_HOME", filepath.Join(base, "other"))
			got := runSync(t, 0, with(args, "--prune")...)
			if !mentions(got.Warnings, "Grok can still load explore-custom from", path) || mentions(got.Warnings, path, "--prune") || readFile(t, path) != before {
				t.Fatal(got.Warnings)
			}
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
			if got := runSync(t, 0, args...); mentions(got.Warnings, path) {
				t.Fatal(got.Warnings)
			}
		})
	}
}
