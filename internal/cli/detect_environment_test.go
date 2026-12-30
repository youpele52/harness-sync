package cli

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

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
