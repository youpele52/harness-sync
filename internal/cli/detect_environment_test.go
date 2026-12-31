package cli

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

func TestDetectSeparatesLauncherAndConfigFailures(t *testing.T) {
	home := syntheticHome(t)
	t.Setenv("COLUMNS", "100")
	t.Setenv("CODEX_HOME", "relative")
	t.Setenv("CLAUDE_CONFIG_DIR", "relative")
	mockLauncher(t, home, "opencode")
	mockLauncher(t, home, "claude")
	var out, stderr bytes.Buffer
	// No desktop locations are available, but the OpenCode launcher was found.
	if code := detectWithDesktop(nil, &out, &stderr, func(string) []string { return nil }); code != 0 {
		t.Fatalf("exit %d: %s", code, &stderr)
	}
	lines := make(map[string]bool)
	for line := range strings.Lines(out.String()) {
		lines[strings.Join(strings.Fields(line), " ")] = true
	}
	for _, want := range []string{
		"Codex No Check failed",
		"Claude Code Yes Check failed",
		"OpenCode Yes Check failed " + filepath.Join("~", ".config", "opencode"),
		"Devin Local Unknown Check failed",
	} {
		if !lines[want] {
			t.Fatalf("missing %q in %s", want, &out)
		}
	}
}

func TestDetectReportsInvalidRootOverride(t *testing.T) {
	home := t.TempDir()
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
	t.Setenv("PI_CODING_AGENT_DIR", "relative")
	var out, stderr bytes.Buffer
	if code := Run([]string{"detect", "--json"}, &out, &stderr); code != 0 {
		t.Fatalf("exit %d: %s", code, &stderr)
	}
	var report detectionReport
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	item := report.Harnesses[3]
	if item.State != "unknown" || !strings.Contains(item.RootResolution, "invalid") || item.Capabilities[1].Extension == nil || item.Capabilities[1].Extension.Status != "not_checked" {
		t.Fatalf("candidate %+v", item)
	}
	out.Reset()
	stderr.Reset()
	custom := filepath.Join(home, "custom")
	if code := Run([]string{"detect", "--json", "--root", "pi=" + custom}, &out, &stderr); code != 0 {
		t.Fatalf("exit %d: %s", code, &stderr)
	}
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if report.Harnesses[3].Root != custom || report.Harnesses[3].RootResolution != "explicit override" {
		t.Fatalf("candidate %+v", report.Harnesses[3])
	}
}
