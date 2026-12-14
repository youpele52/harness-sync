package cli

import (
	"path/filepath"
	"testing"
)

func TestResolveOpenCodeRootRejectsInvalidConfigOverride(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", "relative")
	if _, err := resolveRoot(""); err == nil {
		t.Fatal("relative config override silently ignored")
	}
}

func TestResolveClaudeRootDoesNotIgnoreInvalidOverride(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("CLAUDE_CONFIG_DIR", "relative")
	if _, err := resolveClaudeRoot(""); err == nil {
		t.Fatal("relative override silently ignored")
	}
	custom := filepath.Join(home, "custom")
	t.Setenv("CLAUDE_CONFIG_DIR", custom)
	if got, err := resolveClaudeRoot(""); err != nil || got != custom {
		t.Fatalf("root %q: %v", got, err)
	}
}
