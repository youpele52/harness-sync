package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestDetectDoesNotLaunchPathCandidate(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixture uses a Unix executable")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	clearOmpEnv(t)
	t.Setenv("PI_CODING_AGENT_DIR", filepath.Join(home, "pi"))
	t.Setenv("PATH", home)
	marker := filepath.Join(home, "launched")
	candidate := filepath.Join(home, "opencode")
	if err := os.WriteFile(candidate, []byte("#!/bin/sh\n: > \""+marker+"\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	var out, stderr bytes.Buffer
	if code := detectWithDesktop([]string{"--json"}, &out, &stderr, func(string) []string { return []string{filepath.Join(home, "desktop")} }); code != 0 {
		t.Fatalf("exit %d: %s", code, &stderr)
	}
	var report detectionReport
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, evidence := range report.Harnesses[0].Evidence {
		if strings.Contains(evidence, candidate) && strings.Contains(evidence, "identity unverified") {
			found = true
		}
	}
	if !found {
		t.Fatalf("candidate missing: %+v", report.Harnesses[0])
	}
	if report.Harnesses[0].DiscoveryStatus != "unverified" || report.Harnesses[0].InstallationVerification.Status != "unknown" {
		t.Fatalf("PATH candidate was treated as installation verification: %+v", report.Harnesses[0])
	}
	out.Reset()
	if code := Run([]string{"detect", "--verbose"}, &out, &stderr); code != 0 || !strings.Contains(out.String(), "Installation: not_checked") || !strings.Contains(out.String(), "source not_checked, target not_checked") {
		t.Fatalf("human evidence exit %d: %s %s", code, &out, &stderr)
	}
	if _, err := os.Lstat(marker); !os.IsNotExist(err) {
		t.Fatalf("candidate launched or marker inaccessible: %v", err)
	}
}
