package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOpenCodePackageMetadataDoesNotVerifyNativeSupport(t *testing.T) {
	dir := t.TempDir()
	binary := filepath.Join(dir, "cli.js")
	if err := os.WriteFile(binary, []byte("fixture"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "package.json"), []byte(`{"name":"@opencode/cli","bin":{"opencode":"cli.js"}}`), 0600); err != nil {
		t.Fatal(err)
	}
	check := inspectPackageCandidate(binary, "opencode", knownNpmPackage("opencode"), nil)
	if check == nil || check.Status != "verified" || !strings.Contains(check.Evidence, "native behavior are not verified") {
		t.Fatalf("OpenCode check %+v", check)
	}
}

func TestCopilotMetadataRequiresStandalonePackage(t *testing.T) {
	dir := t.TempDir()
	binary := filepath.Join(dir, "cli.js")
	if err := os.WriteFile(binary, []byte("fixture"), 0700); err != nil {
		t.Fatal(err)
	}
	metadata := filepath.Join(dir, "package.json")
	if err := os.WriteFile(metadata, []byte(`{"name":"@github/copilot","bin":{"copilot":"cli.js"}}`), 0600); err != nil {
		t.Fatal(err)
	}
	if check := inspectPackageCandidate(binary, "copilot", knownNpmPackage("copilot"), nil); check == nil || check.Status != "verified" {
		t.Fatalf("standalone check %+v", check)
	}
	if err := os.WriteFile(metadata, []byte(`{"name":"gh-copilot","bin":{"copilot":"cli.js"}}`), 0600); err != nil {
		t.Fatal(err)
	}
	if check := inspectPackageCandidate(binary, "copilot", knownNpmPackage("copilot"), nil); check != nil {
		t.Fatalf("legacy package accepted: %+v", check)
	}
}

func TestCodexPackageMetadataIsOnlyNamedEvidence(t *testing.T) {
	dir := t.TempDir()
	binary := filepath.Join(dir, "cli.js")
	if err := os.WriteFile(binary, []byte("fixture"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "package.json"), []byte(`{"name":"@openai/codex","version":"0.0.0-fixture","bin":{"codex":"cli.js"}}`), 0600); err != nil {
		t.Fatal(err)
	}
	check := inspectPackageCandidate(binary, "codex", knownNpmPackage("codex"), nil)
	if check == nil || check.Status != "verified" || !strings.Contains(check.Evidence, "native behavior are not verified") {
		t.Fatalf("Codex package check: %+v", check)
	}
}

func TestPiCorePackageMetadataDoesNotVerifyExtension(t *testing.T) {
	dir := t.TempDir()
	binary := filepath.Join(dir, "cli.js")
	if err := os.WriteFile(binary, []byte("fixture"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "package.json"), []byte(`{"name":"@earendil-works/pi-coding-agent","version":"1.0.0-fixture","bin":{"pi":"cli.js"}}`), 0600); err != nil {
		t.Fatal(err)
	}
	check := inspectPackageCandidate(binary, "pi", knownNpmPackage("pi"), nil)
	if check == nil || check.Status != "verified" || !strings.Contains(check.Evidence, "native behavior are not verified") {
		t.Fatalf("Pi core check: %+v", check)
	}
}

func TestClaudePackageMetadataCheck(t *testing.T) {
	dir := t.TempDir()
	binary := filepath.Join(dir, "cli.js")
	if err := os.WriteFile(binary, []byte("fixture"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "package.json"), []byte(`{"name":"@anthropic-ai/claude-code","version":"0.0.0-fixture","bin":{"claude":"cli.js"}}`), 0600); err != nil {
		t.Fatal(err)
	}
	check := inspectPackageCandidate(binary, "claude", knownNpmPackage("claude-code"), nil)
	if check == nil || check.Status != "verified" || check.CandidateVersion != "0.0.0-fixture" {
		t.Fatalf("Claude package check: %+v", check)
	}
}

func TestPackageMetadataCheckIsNarrowAndDoesNotLaunch(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("APPDATA", filepath.Join(home, "appdata"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	for _, key := range []string{"CLAUDE_CONFIG_DIR", "CODEX_HOME", "PI_CODING_AGENT_DIR", "OMP_PROFILE", "PI_PROFILE", "PI_CONFIG_DIR", "GEMINI_CLI_HOME", "COPILOT_HOME"} {
		t.Setenv(key, "")
	}
	binDir := filepath.Join(home, "bin")
	packageDir := filepath.Join(home, "node_modules", "@google", "gemini-cli")
	if err := os.MkdirAll(filepath.Join(packageDir, "dist"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(binDir, 0700); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(home, "launched")
	executable := filepath.Join(packageDir, "dist", "index.js")
	if err := os.WriteFile(executable, []byte("#!/bin/sh\n: > \""+marker+"\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	launcher := filepath.Join(binDir, "gemini")
	if err := os.Symlink(executable, launcher); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	t.Setenv("PATH", binDir)
	metadata := filepath.Join(packageDir, "package.json")
	valid := `{"name":"@google/gemini-cli","version":"1.2.3","bin":{"gemini":"dist/index.js"}}`
	if err := os.WriteFile(metadata, []byte(valid), 0600); err != nil {
		t.Fatal(err)
	}
	var out, stderr bytes.Buffer
	if code := Run([]string{"detect", "--json"}, &out, &stderr); code != 0 {
		t.Fatalf("exit %d: %s", code, &stderr)
	}
	var report detectionReport
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	gemini := report.Harnesses[5]
	checks := gemini.InstallationVerification.NamedChecks
	resolvedMetadata, err := filepath.EvalSymlinks(metadata)
	if err != nil {
		t.Fatal(err)
	}
	if gemini.State != "unverified" || gemini.InstallationVerification.Status != "unverified" || gemini.Version != "unknown" || len(checks) != 1 || checks[0].Status != "verified" || checks[0].CandidateVersion != "1.2.3" || len(checks[0].AttemptedPaths) != 3 || checks[0].AttemptedPaths[0] != launcher || checks[0].AttemptedPaths[2] != resolvedMetadata || !strings.Contains(checks[0].Evidence, "not verified") {
		t.Fatalf("evidence %+v", gemini)
	}
	if _, err := os.Lstat(marker); !os.IsNotExist(err) {
		t.Fatalf("candidate launched: %v", err)
	}
	invalid := []string{
		`{"name":"other","bin":{"gemini":"dist/index.js"}}`,
		`{"name":"@google/gemini-cli","bin":{"gemini":"../outside"}}`,
		`{"name":"@google/gemini-cli","name":"@google/gemini-cli","bin":"dist/index.js"}`,
		`{"name":"@google/gemini-cli","bin":{"gemini":"dist/index.js","gemini":"dist/index.js"}}`,
	}
	for _, content := range invalid {
		if err := os.WriteFile(metadata, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
		if check := inspectPackageCandidate(launcher, "gemini", "@google/gemini-cli", nil); check != nil {
			t.Fatalf("invalid metadata accepted: %s: %+v", content, check)
		}
	}
	out.Reset()
	if code := Run([]string{"detect", "--json"}, &out, &stderr); code != 0 {
		t.Fatalf("unknown metadata exit %d: %s", code, &stderr)
	}
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	verification := report.Harnesses[5].InstallationVerification
	if verification.Status != "unknown" || len(verification.NamedChecks) != 1 || verification.NamedChecks[0].Status != "unknown" {
		t.Fatalf("unmatched metadata was misrepresented: %+v", verification)
	}
	if err := os.WriteFile(metadata, []byte(valid), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(metadata, metadata+".saved"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(metadata+".saved", metadata); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if check := inspectPackageCandidate(launcher, "gemini", "@google/gemini-cli", nil); check != nil {
		t.Fatalf("symlinked package metadata accepted: %+v", check)
	}
}
