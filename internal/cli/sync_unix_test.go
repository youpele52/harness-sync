//go:build darwin || linux

package cli

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSyncMigratePython(t *testing.T) {
	for name, linked := range map[string]bool{"complete": false, "linked skill in the source": true} {
		t.Run(name, func(t *testing.T) { migratePython(t, linked) })
	}
}

func migratePython(t *testing.T, linked bool) {
	syntheticHome(t)
	src, home := pythonFixture(t)
	if linked {
		if err := os.Symlink(src, filepath.Join(src, "skills", "zed")); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("HOME", home)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, ".claude"))
	t.Setenv("CODEX_HOME", filepath.Join(home, ".codex"))
	t.Setenv("PI_CODING_AGENT_DIR", filepath.Join(home, ".pi/agent"))
	args := []string{"--source", "opencode", "--source-root", src, "--target", "claude-code", "--target", "pi", "--target", "codex", "--prepare-pi-agents"}
	runSync(t, 0, args...)
	runSync(t, 0, append(args, "--migrate-python", "--dry-run")...)
	runSync(t, 0, append(args, "--migrate-python")...)
	if got := runSync(t, 0, append(args, "--status")...); got.Status != "clean" {
		t.Fatal(got)
	}
	if info, err := os.Lstat(filepath.Join(home, ".claude/agents/example-agent.md")); err != nil || !info.Mode().IsRegular() {
		t.Fatal("not migrated", err)
	}
}

func TestSyncParentAliasRejected(t *testing.T) {
	base := syntheticHome(t)
	target := filepath.Join(base, ".claude")
	if err := os.Mkdir(target, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(base, filepath.Join(target, "agents")); err != nil {
		t.Fatal(err)
	}
	runSync(t, 3, "--source", "opencode", "--target", "claude-code")
	if _, err := os.Stat(filepath.Join(base, "review.md")); !os.IsNotExist(err) {
		t.Fatal("followed alias")
	}
}
