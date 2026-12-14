package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestDetectCandidatesArePassive(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("APPDATA", filepath.Join(home, "appdata"))
	t.Setenv("PATH", "")
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, "custom-claude"))
	t.Setenv("CODEX_HOME", "")
	t.Setenv("PI_CODING_AGENT_DIR", "")
	t.Setenv("GEMINI_CLI_HOME", "")
	t.Setenv("COPILOT_HOME", "")
	if err := os.MkdirAll(filepath.Join(home, ".cursor"), 0700); err != nil {
		t.Fatal(err)
	}
	before := snapshot(t, home)
	var out, stderr bytes.Buffer
	if code := detectWithDesktop([]string{"--json"}, &out, &stderr, func(string) []string { return []string{filepath.Join(home, "desktop")} }); code != 0 {
		t.Fatalf("exit %d: %s", code, &stderr)
	}
	var report detectionReport
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if report.FormatVersion != 1 || report.Scope != "passive-candidates" || len(report.Harnesses) != 8 {
		t.Fatalf("unexpected report: %+v", report)
	}
	for _, item := range report.Harnesses {
		if item.State != "unverified" && item.State != "not_found_in_checked_locations" && item.State != "unknown" {
			t.Fatalf("claimed installation: %+v", item)
		}
		if item.DiscoveryStatus != item.State || item.InstallationVerification.Status != "not_checked" || item.InstallationVerification.CheckedScope == "" || item.InstallationVerification.Evidence == "" {
			t.Fatalf("discovery and installation evidence: %+v", item)
		}
		if len(item.CheckedScope) == 0 {
			t.Fatalf("missing checked scope: %+v", item)
		}
		if len(item.Capabilities) != 2 || item.Capabilities[0].Status != "not_checked" || item.Capabilities[1].Status != "not_checked" || item.Capabilities[0].SourceStatus != "not_checked" || item.Capabilities[1].TargetStatus != "not_checked" {
			t.Fatalf("claimed capability: %+v", item)
		}
	}
	if !strings.Contains(report.Harnesses[3].Capabilities[1].Evidence[0], "extension not verified") {
		t.Fatal("Pi extension evidence is not explicit")
	}
	if report.Harnesses[1].Root != filepath.Join(home, "custom-claude") {
		t.Fatal(report.Harnesses[1])
	}
	if surfaces := report.Harnesses[4].Capabilities[1].Surfaces; len(surfaces) != 2 || surfaces[0].Status != "not_checked" || surfaces[1].Status != "unsupported" || surfaces[1].Scope != "user agents" {
		t.Fatalf("Cursor agent surfaces: %+v", surfaces)
	}
	if report.Harnesses[0].State != "not_found_in_checked_locations" {
		t.Fatalf("unexpected OpenCode candidate: %+v", report.Harnesses[0])
	}
	if report.Harnesses[4].State != "unverified" || len(report.Harnesses[4].Evidence) != 1 || !strings.Contains(report.Harnesses[4].Evidence[0], "not installation proof") {
		t.Fatal(report.Harnesses[4])
	}
	if after := snapshot(t, home); !reflect.DeepEqual(before, after) {
		t.Fatalf("detection wrote files: %v", after)
	}
}

func TestDetectRejectsUnexpectedArguments(t *testing.T) {
	var out, stderr bytes.Buffer
	if got := Run([]string{"detect", "unexpected"}, &out, &stderr); got != 2 {
		t.Fatalf("exit %d", got)
	}
}
