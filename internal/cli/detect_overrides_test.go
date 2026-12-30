package cli

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"testing"
)

func TestDetectMissingRootOverrideDoesNotImplyInstallation(t *testing.T) {
	home := t.TempDir()
	root := filepath.Join(home, "custom")
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("PATH", "")
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("CODEX_HOME", "")
	t.Setenv("GEMINI_CLI_HOME", "")
	t.Setenv("COPILOT_HOME", "")
	t.Setenv("APPDATA", filepath.Join(home, "appdata"))
	clearOmpEnv(t)
	t.Setenv("PI_CODING_AGENT_DIR", filepath.Join(home, "pi"))
	var out, stderr bytes.Buffer
	if code := detectWithDesktop([]string{"--json", "--root", "cursor=" + root}, &out, &stderr, func(string) []string { return []string{filepath.Join(home, "desktop")} }); code != 0 {
		t.Fatalf("exit %d: %s", code, &stderr)
	}
	var report detectionReport
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if omp := report.Harnesses[8]; omp.Name != "omp" || omp.State != "not_found_in_checked_locations" || omp.Root != filepath.Join(home, "pi") {
		t.Fatalf("Pi's folder counted as omp: %+v", omp)
	}
	candidate := report.Harnesses[4]
	if candidate.Root != root || candidate.State != "not_found_in_checked_locations" || len(candidate.Evidence) == 0 || candidate.Evidence[0] != "explicit config root (not installation proof)" {
		t.Fatalf("candidate: %+v", candidate)
	}
}

func TestDetectRejectsLegacyDevinRootOverride(t *testing.T) {
	legacy := filepath.Join(t.TempDir(), ".codeium", "windsurf")
	var out, stderr bytes.Buffer
	if code := Run([]string{"detect", "--json", "--root", "devin-local=" + legacy}, &out, &stderr); code != 2 {
		t.Fatalf("exit %d: %s", code, &stderr)
	}
}

func TestDetectRootOverrideRejectsInvalidValues(t *testing.T) {
	absolute := filepath.Join(t.TempDir(), "root")
	for _, args := range [][]string{
		{"--root", "cursor=relative"}, {"--root", "unknown=" + absolute}, {"--root", "cursor=" + absolute, "--root", "cursor=" + absolute},
	} {
		var out, stderr bytes.Buffer
		if code := Run(append([]string{"detect"}, args...), &out, &stderr); code != 2 {
			t.Fatalf("args %v exit %d: %s", args, code, &stderr)
		}
	}
}
