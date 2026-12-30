//go:build darwin || linux

package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func syncPythonHome(t *testing.T) (string, string) {
	t.Helper()
	source, home := pythonFixture(t)
	for env, rel := range map[string]string{"HOME": ".", "XDG_CONFIG_HOME": ".config", "CLAUDE_CONFIG_DIR": ".claude", "CODEX_HOME": ".codex", "PI_CODING_AGENT_DIR": ".pi/agent"} {
		t.Setenv(env, filepath.Join(home, rel))
	}
	for _, name := range []string{"OMP_PROFILE", "PI_PROFILE", "PI_CONFIG_DIR", "GROK_HOME", "GEMINI_CLI_HOME"} {
		t.Setenv(name, "")
	}
	return source, home
}

func TestSyncMatchingPythonInstallIsReadOnlyWithoutMigrationFlag(t *testing.T) {
	source, home := syncPythonHome(t)
	args := []string{"--source", "opencode", "--source-root", source, "--target", "claude-code", "--target", "codex", "--target", "pi", "--prepare-pi-agents"}
	// The shared Codex root is a separate destination from Python's .codex/skills.
	shared := filepath.Join(home, ".agents/skills")
	if err := os.MkdirAll(shared, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(source, "skills/example"), filepath.Join(shared, "example")); err != nil {
		t.Fatal(err)
	}
	// Include the pre-existing Python Pi discovery entry, not a missing new output.
	settings, err := json.Marshal(map[string][]string{"skills": {filepath.Join(source, "skills")}})
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(home, ".pi/agent/settings.json"), settings, 0600); err != nil {
		t.Fatal(err)
	}
	before := snapshotFilteredFixture(t, filepath.Dir(home))

	for _, mode := range [][]string{{"--dry-run"}, {"--status"}, {}} {
		got := runSync(t, 0, append(args, mode...)...)
		if got.Status != "clean" || len(got.Operations) != 0 || len(got.Conflicts) != 0 || len(got.Completed) != 0 {
			t.Fatalf("mode %v did not preserve matching Python install: %+v", mode, got)
		}
		if after := snapshotFilteredFixture(t, filepath.Dir(home)); !reflect.DeepEqual(before, after) {
			t.Fatalf("mode %v wrote while Python install matched", mode)
		}
	}
	if _, err := os.Lstat(syncManifestPath(t)); !os.IsNotExist(err) {
		t.Fatalf("matched install was adopted into a manifest: %v", err)
	}
}

func TestSyncMatchingPythonInstallAndPartialNewTarget(t *testing.T) {
	source, home := syncPythonHome(t)
	args := []string{"--source", "opencode", "--source-root", source, "--target", "claude-code", "--target", "grok"}
	agentLink := filepath.Join(home, ".claude/agents/example-agent.md")
	skillLink := filepath.Join(home, ".claude/skills/example")
	agentBefore, err := os.Readlink(agentLink)
	if err != nil {
		t.Fatal(err)
	}
	skillBefore, err := os.Readlink(skillLink)
	if err != nil {
		t.Fatal(err)
	}

	got := runSync(t, 0, args...)
	if got.Status != "synced" || len(got.Completed) == 0 || len(got.Conflicts) != 0 {
		t.Fatalf("partial target sync: %+v", got)
	}
	if current, err := os.Readlink(agentLink); err != nil || current != agentBefore {
		t.Fatalf("matching Python agent link changed: %q, %v", current, err)
	}
	if current, err := os.Readlink(skillLink); err != nil || current != skillBefore {
		t.Fatalf("matching Python skill link changed: %q, %v", current, err)
	}
	for _, path := range []string{filepath.Join(home, ".grok/agents/example-agent.md"), filepath.Join(home, ".grok/skills/example")} {
		if _, err := os.Lstat(path); err != nil {
			t.Fatalf("new target output missing at %s: %v", path, err)
		}
	}
}

func TestSyncPruneLeavesUnknownUnownedPythonHomeEntriesAlone(t *testing.T) {
	source, home := syncPythonHome(t)
	unknownFile := filepath.Join(home, ".claude/agents/manual.md")
	unknownLink := filepath.Join(home, ".claude/skills/manual")
	if err := os.WriteFile(unknownFile, []byte("user-owned file\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(source, "skills/example"), unknownLink); err != nil {
		t.Fatal(err)
	}
	linkBefore, err := os.Readlink(unknownLink)
	if err != nil {
		t.Fatal(err)
	}
	args := []string{"--source", "opencode", "--source-root", source, "--target", "claude-code", "--prune"}
	got := runSync(t, 0, args...)
	if got.Status != "clean" || len(got.Operations) != 0 || len(got.Conflicts) != 0 {
		t.Fatalf("unknown entries affected prune: %+v", got)
	}
	if data, err := os.ReadFile(unknownFile); err != nil || string(data) != "user-owned file\n" {
		t.Fatalf("unknown file changed: %q, %v", data, err)
	}
	if linkAfter, err := os.Readlink(unknownLink); err != nil || linkAfter != linkBefore {
		t.Fatalf("unknown link changed: %q, %v", linkAfter, err)
	}
	if _, err := os.Lstat(syncManifestPath(t)); !os.IsNotExist(err) {
		t.Fatalf("unknown entries were adopted into a manifest: %v", err)
	}
}

func TestSyncMatchingPythonInstallRejectsTamperedOrForeignOutputs(t *testing.T) {
	for _, scenario := range []string{"tampered generated content", "foreign link"} {
		t.Run(scenario, func(t *testing.T) {
			source, home := syncPythonHome(t)
			agentLink := filepath.Join(home, ".claude/agents/example-agent.md")
			if scenario == "tampered generated content" {
				generated, err := os.Readlink(agentLink)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(generated, []byte("tampered generated output\n"), 0600); err != nil {
					t.Fatal(err)
				}
			} else {
				if err := os.Remove(agentLink); err != nil {
					t.Fatal(err)
				}
				foreign := filepath.Join(home, "foreign-agent.md")
				if err := os.WriteFile(foreign, []byte("foreign content\n"), 0600); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(foreign, agentLink); err != nil {
					t.Fatal(err)
				}
			}
			args := []string{"--source", "opencode", "--source-root", source, "--target", "claude-code"}
			got := runSync(t, 3, args...)
			if got.Status != "conflict" || len(got.Conflicts) == 0 || len(got.Completed) != 0 {
				t.Fatalf("unsafe Python output was not protected: %+v", got)
			}
			if _, err := os.Lstat(syncManifestPath(t)); !os.IsNotExist(err) {
				t.Fatalf("unsafe Python output was adopted: %v", err)
			}
		})
	}
}

func syncManifestPath(t *testing.T) string {
	t.Helper()
	dir, err := preferenceDir("")
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Join(dir, "manifest.json")
}

func TestSyncPythonSavedSourceUpdatesOnlyChangedDefinition(t *testing.T) {
	source, home := syncPythonHome(t)
	// The fixture uses a custom OpenCode root. Select the harness once, then
	// supply its location, never a migration flag or per-run source override.
	stateDir := filepath.Join(home, "private-state")
	a := answers{t: t}
	a.run(0, "source", "set", "opencode", "--state-dir", stateDir)
	args := []string{"--source-root", source, "--target", "claude-code", "--state-dir", stateDir}
	if got := runSync(t, 0, args...); got.Status != "clean" {
		t.Fatal(got)
	}
	path := filepath.Join(home, ".claude/agents/example-agent.md")
	oldTarget, err := os.Readlink(path)
	if err != nil {
		t.Fatal(err)
	}
	old, err := os.ReadFile(oldTarget)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(source, "agents/example-agent.md"), []byte("---\ndescription: Example agent\nmode: subagent\n---\nUpdated prompt.\n"), 0600); err != nil {
		t.Fatal(err)
	}
	before := snapshotFilteredFixture(t, filepath.Dir(home))
	preview := runSync(t, 0, append(args, "--dry-run")...)
	if len(preview.Operations) != 1 || preview.Operations[0].Destination != path || preview.Operations[0].Action != "update" {
		t.Fatal(preview)
	}
	if !reflect.DeepEqual(before, snapshotFilteredFixture(t, filepath.Dir(home))) {
		t.Fatal("preview changed files")
	}
	got := runSync(t, 0, args...)
	if len(got.Completed) != 1 || got.Completed[0] != path {
		t.Fatal(got)
	}
	if backup, err := os.ReadFile(filepath.Join(got.Backup, "item-000000")); err != nil || string(backup) != oldTarget {
		t.Fatal("missing old link backup", err)
	}
	if data, err := os.ReadFile(oldTarget); err != nil || string(data) != string(old) {
		t.Fatal("modified Python-generated file", err)
	}
	if data, err := os.ReadFile(path); err != nil || !strings.Contains(string(data), "Updated prompt.") {
		t.Fatal("agent not updated", err)
	}
	if got := runSync(t, 0, args...); got.Status != "clean" || got.Backup != "" {
		t.Fatal(got)
	}
}
