package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"harness-sync/internal/syncer"
)

// Exercise the executable dispatch only with a private environment, including
// all per-harness homes and launcher discovery. Never touch an installed app.
func syntheticHome(t *testing.T) string {
	t.Helper()
	t.Setenv("KIRO_HOME", "")
	t.Setenv("KIRO_AGENT_CONFIG_DIR", "")
	base := t.TempDir()
	for name, sub := range map[string]string{"HOME": ".", "USERPROFILE": ".", "APPDATA": "appdata", "LOCALAPPDATA": "local", "ProgramFiles": "programs", "XDG_CONFIG_HOME": ".config", "XDG_DATA_HOME": "data", "CODEX_HOME": ".codex", "CLAUDE_CONFIG_DIR": ".claude", "GEMINI_CLI_HOME": ".", "COPILOT_HOME": ".copilot", "PATH": "bin"} {
		t.Setenv(name, filepath.Join(base, sub))
	}
	clearOmpEnv(t)
	for _, dir := range []string{"bin", ".config/opencode/agents", ".config/opencode/skills/example/assets"} {
		if err := os.MkdirAll(filepath.Join(base, dir), 0700); err != nil {
			t.Fatal(err)
		}
	}
	for name, body := range map[string]string{"opencode.json": "{}", "agents/review.md": "---\ndescription: Review\nmode: subagent\n---\nPrompt\n", "skills/example/SKILL.md": "---\nname: example\ndescription: Example\n---\nBody\n", "skills/example/assets/readme": "asset"} {
		if err := os.WriteFile(filepath.Join(base, ".config/opencode", name), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	return base
}

func runSync(t *testing.T, code int, args ...string) syncer.Report {
	t.Helper()
	var out, stderr bytes.Buffer
	if got := Main(append(args, "--json"), &out, &stderr); got != code {
		t.Fatalf("%v: exit %d %s %s", args, got, &out, &stderr)
	}
	var r syncer.Report
	if err := json.Unmarshal(out.Bytes(), &r); err != nil || r.Exit != code {
		t.Fatalf("%v: %s %s", err, &out, &stderr)
	}
	return r
}

func TestSyncLifecycle(t *testing.T) {
	base := syntheticHome(t)
	source := filepath.Join(base, ".config/opencode")
	target := filepath.Join(base, ".claude")
	args := []string{"--source", "opencode", "--target", "claude-code"}
	if got := runSync(t, 0, append(args, "--dry-run")...); got.Status != "planned" || len(got.Operations) != 2 {
		t.Fatal(got)
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatal("dry-run wrote target")
	}
	if got := runSync(t, 0, args...); got.Status != "synced" || len(got.Completed) != 2 {
		t.Fatal(got)
	}
	if got := runSync(t, 0, args...); got.Status != "clean" || got.Backup != "" {
		t.Fatal(got)
	}
	if got := runSync(t, 0, append(args, "--status")...); got.Status != "clean" {
		t.Fatal(got)
	}
	asset, err := os.ReadFile(filepath.Join(target, "skills/example/assets/readme"))
	if err != nil || string(asset) != "asset" {
		t.Fatal(string(asset), err)
	}
	agent := filepath.Join(source, "agents/review.md")
	out := filepath.Join(target, "agents/review.md")
	old, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(agent, []byte("---\ndescription: Review\nmode: subagent\n---\nNew prompt\n"), 0600); err != nil {
		t.Fatal(err)
	}
	runSync(t, 3, append(args, "--status")...)
	updated := runSync(t, 0, args...)
	if len(updated.Completed) != 1 {
		t.Fatal(updated)
	}
	backup, err := os.ReadFile(filepath.Join(updated.Backup, "item-000000"))
	if err != nil || !bytes.Equal(backup, old) {
		t.Fatal("invalid backup", err)
	}
	if err = os.Rename(agent, filepath.Join(base, "old-agent")); err != nil {
		t.Fatal(err)
	}
	if got := runSync(t, 0, args...); got.Status != "stale" {
		t.Fatal(got)
	}
	runSync(t, 3, append(args, "--status", "--prune")...)
	if _, err = os.Stat(out); err != nil {
		t.Fatal(err)
	}
	runSync(t, 0, append(args, "--prune")...)
	if _, err = os.Stat(out); !os.IsNotExist(err) {
		t.Fatal("stale agent remains")
	}
	runSync(t, 0, append(args, "--status")...)
}

func TestSyncParallelAndForeign(t *testing.T) {
	base := syntheticHome(t)
	args := []string{"--source", "opencode", "--prepare-pi-agents"}
	for _, name := range []string{"claude-code", "codex", "pi", "antigravity", "muse", "copilot", "devin-local", "grok", "omp"} {
		args = append(args, "--target", name)
	}
	foreign := filepath.Join(base, ".claude/agents/review.md")
	if err := os.MkdirAll(filepath.Dir(foreign), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(foreign, []byte("mine"), 0600); err != nil {
		t.Fatal(err)
	}
	if got := runSync(t, 3, args...); len(got.Conflicts) != 1 || len(got.Completed) != 0 {
		t.Fatal(got)
	}
	if _, err := os.Stat(filepath.Join(base, ".codex")); !os.IsNotExist(err) {
		t.Fatal("partial writes on conflict")
	}
	if err := os.Rename(foreign, foreign+".saved"); err != nil {
		t.Fatal(err)
	}
	if got := runSync(t, 0, args...); len(got.Completed) != 18 {
		t.Fatal(got)
	}
	if got := runSync(t, 0, append(args, "--status")...); got.Status != "clean" {
		t.Fatal(got)
	}
	if err := os.WriteFile(foreign, []byte("manual edit"), 0600); err != nil {
		t.Fatal(err)
	}
	runSync(t, 3, append(args, "--prune")...)
	if data, err := os.ReadFile(foreign); err != nil || string(data) != "manual edit" {
		t.Fatal("lost user edit")
	}
}

func TestSyncCopiesAndPrune(t *testing.T) {
	base := syntheticHome(t)
	args := []string{"--source", "opencode", "--target", "claude-code", "--copy-skills"}
	source := filepath.Join(base, ".config/opencode/skills/example")
	target := filepath.Join(base, ".claude/skills/example")
	runSync(t, 0, args...)
	if err := os.WriteFile(filepath.Join(source, "assets/readme"), []byte("new"), 0600); err != nil {
		t.Fatal(err)
	}
	runSync(t, 3, append(args, "--status")...)
	runSync(t, 0, args...)
	if data, err := os.ReadFile(filepath.Join(target, "assets/readme")); err != nil || string(data) != "new" {
		t.Fatal("missing update", err)
	}
	if err := os.Rename(source, filepath.Join(base, "old-skill")); err != nil {
		t.Fatal(err)
	}
	runSync(t, 0, append(args, "--prune")...)
	if _, err := os.Lstat(target); !os.IsNotExist(err) {
		t.Fatal("stale copy remains")
	}
}

func TestSyncPreferenceSwitchAndPending(t *testing.T) {
	base := syntheticHome(t)
	args := []string{"--target", "grok"}
	runSync(t, 0, append(args, "--source", "opencode")...)
	if err := os.MkdirAll(filepath.Join(base, ".claude/skills/example"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(base, ".claude/skills/example/SKILL.md"), []byte("---\nname: example\ndescription: New\n---\nReplacement\n"), 0600); err != nil {
		t.Fatal(err)
	}
	var out, stderr bytes.Buffer
	if Main([]string{"source", "set", "claude-code"}, &out, &stderr) != 0 {
		t.Fatal(stderr.String())
	}
	runSync(t, 3, args...)
	runSync(t, 0, append(args, "--switch-source")...)
	data, err := os.ReadFile(filepath.Join(base, ".grok/skills/example/SKILL.md"))
	if err != nil || !bytes.Contains(data, []byte("Replacement")) {
		t.Fatal("failed retarget", err)
	}
	if Main([]string{"source", "reset"}, &out, &stderr) != 0 {
		t.Fatal(stderr.String())
	}
	dir, err := preferenceDir("")
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, "sync-pending.json"), []byte("interrupted"), 0600); err != nil {
		t.Fatal(err)
	}
	if got := runSync(t, 3, append(args, "--source", "opencode", "--switch-source")...); got.Status != "error" {
		t.Fatal(got)
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
}

// mockLauncher makes a harness an automatic target. It is never executed.
func mockLauncher(t *testing.T, base, name string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	path := filepath.Join(base, "bin", name)
	writeFile(t, path, "fixture")
	if err := os.Chmod(path, 0700); err != nil {
		t.Fatal(err)
	}
}
