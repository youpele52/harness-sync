package opencode

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func fixture(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for _, dir := range []string{"skills", "agents"} {
		if err := os.Mkdir(filepath.Join(root, dir), 0700); err != nil {
			t.Fatal(err)
		}
	}
	for name, body := range files {
		file := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestInspectPortability(t *testing.T) {
	root := fixture(t, map[string]string{
		"opencode.json":           `{ "provider": {} }`,
		"agents/review.md":        "---\r\ndescription: >\r\n  Review\r\n  changes\r\nmode: subagent\r\ntools:\r\n  read: true\r\n---\r\nReview.\r\n",
		"skills/normal/SKILL.md":  "---\nname: normal\ndescription: 'A skill'\n---\nBody\n",
		"skills/browser/SKILL.md": "---\ndescription: Browser only\n---\nbrowser_click\n",
		"skills/local/SKILL.md":   "---\ndescription: Local only\ncompatibility: OpenCode\n---\nBody\n",
		"skills/cli/SKILL.md":     "---\ndescription: Portable CLI\ncompatibility:\n  - OpenCode\n---\nRun `uv run example`.\n",
		"skills/missing/SKILL.md": "---\ndescription: Requires executables\nmetadata:\n  requires:\n    bins:\n      - zeta\n      - alpha\n  clawdbot:\n    requires:\n      bins: [\"zeta\"]\n---\nBody\n",
	})
	inv, portability, err := Inspect(root, func(bin string) bool { return bin == "uv" })
	if err != nil {
		t.Fatal(err)
	}
	want := Inventory{Skills: []string{"browser", "cli", "local", "missing", "normal"}, Agents: []string{"review"}, SkillCount: 5, AgentCount: 1}
	if !reflect.DeepEqual(inv, want) {
		t.Fatalf("inventory = %#v", inv)
	}
	if !reflect.DeepEqual(portability.Shared, []string{"cli", "normal"}) || len(portability.Warnings) != 1 {
		t.Fatalf("portability = %#v", portability)
	}
	wantExcluded := []Exclusion{
		{Name: "browser", Reason: "requires OpenCode-only browser_* primitives"},
		{Name: "local", Reason: "declares compatibility: opencode and has no portable CLI path"},
		{Name: "missing", Reason: "documented prerequisite binaries unavailable: alpha, zeta"},
	}
	if !reflect.DeepEqual(portability.Excluded, wantExcluded) {
		t.Fatalf("excluded = %#v", portability.Excluded)
	}
}

func TestInspectRejectsInvalidSource(t *testing.T) {
	for _, tc := range []struct{ name, agent, config, message string }{
		{"bad envelope", "not frontmatter", `{}`, "opening frontmatter"},
		{"duplicate key", "---\ndescription: one\ndescription: two\n---\n", `{}`, "duplicate frontmatter key"},
		{"invalid mode", "---\ndescription: test\nmode: [\"all\"]\n---\n", `{}`, "invalid OpenCode mode"},
		{"invalid name", "---\nname: other\ndescription: test\n---\n", `{}`, "declared name"},
		{"duplicate inline", "---\ndescription: test\n---\n", `{"agent":{"review":{}}}`, "duplicates a canonical file"},
		{"invalid config", "---\ndescription: test\n---\n", `null`, "must be an object"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := fixture(t, map[string]string{"opencode.json": tc.config, "agents/review.md": tc.agent})
			_, _, err := Inspect(root, func(string) bool { return false })
			if err == nil || !strings.Contains(err.Error(), tc.message) {
				t.Fatalf("error = %v; want %q", err, tc.message)
			}
		})
	}
}

func TestInspectRejectsSymlinkSkillDirectory(t *testing.T) {
	root := fixture(t, map[string]string{"opencode.json": `{}`, "other/SKILL.md": "---\ndescription: valid\n---\n"})
	if err := os.Symlink("../other", filepath.Join(root, "skills", "linked")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if _, _, err := Inspect(root, func(string) bool { return false }); err == nil {
		t.Fatal("symlinked skill directory was imported")
	}
}

func TestInspectRejectsSymlinkDefinition(t *testing.T) {
	root := fixture(t, map[string]string{"opencode.json": `{}`, "outside.md": "---\ndescription: valid\n---\n"})
	if err := os.Symlink("../outside.md", filepath.Join(root, "agents", "link.md")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	_, _, err := Inspect(root, func(string) bool { return false })
	if err == nil || !strings.Contains(err.Error(), "real regular file") {
		t.Fatalf("error = %v", err)
	}
}
