package bootstrap

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"harness-sync/internal/securefs"
)

func TestPiValidatesAbsoluteExistingRootsBeforeCommands(t *testing.T) {
	root, backup := makeRoots(t)
	fake := &fakeRunner{}
	if _, err := pi(filepath.Base(root), backup, fake); err == nil {
		t.Fatal("relative Pi root accepted")
	}
	if _, err := pi(root, filepath.Join(backup, "missing"), fake); err == nil {
		t.Fatal("missing backup directory accepted")
	}
	if len(fake.calls) != 0 {
		t.Fatalf("Pi commands ran before path validation: %#v", fake.calls)
	}
}

func TestPiRequiresPrivateBackupDirectory(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows directory privacy is validated through ACLs")
	}
	root, backup := makeRoots(t)
	if err := os.Chmod(backup, 0755); err != nil {
		t.Fatal(err)
	}
	if _, err := pi(root, backup, &fakeRunner{}); err == nil || !strings.Contains(err.Error(), "must be private") {
		t.Fatalf("error = %v", err)
	}
}

func TestPiRequiresBackupOutsidePiRoot(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "pi")
	backup := filepath.Join(root, "backup")
	if err := os.MkdirAll(filepath.Dir(backup), 0700); err != nil {
		t.Fatal(err)
	}
	if err := securefs.MkdirPrivate(backup); err != nil {
		t.Fatal(err)
	}
	if _, err := pi(root, backup, &fakeRunner{}); err == nil || !strings.Contains(err.Error(), "outside the Pi root") {
		t.Fatalf("error = %v", err)
	}
}

func TestPiRejectsInvalidSettingsBeforeBackupOrCommands(t *testing.T) {
	root, backup := makeRoots(t)
	settings := filepath.Join(root, "settings.json")
	if err := os.WriteFile(settings, []byte(`{"packages":"not-an-array"}`), 0600); err != nil {
		t.Fatal(err)
	}
	fake := &fakeRunner{}
	if _, err := pi(root, backup, fake); err == nil {
		t.Fatal("invalid packages accepted")
	}
	if len(fake.calls) != 0 {
		t.Fatalf("Pi commands ran on invalid settings: %#v", fake.calls)
	}
	backups, err := filepath.Glob(filepath.Join(backup, "pi-settings-*.json"))
	if err != nil || len(backups) != 0 {
		t.Fatalf("invalid settings were backed up: %v, %v", backups, err)
	}
}

func TestPiPreservesBackupWhenDoctorFails(t *testing.T) {
	root, backup := makeRoots(t)
	original := []byte(`{"theme":"dark"}`)
	if err := os.WriteFile(filepath.Join(root, "settings.json"), original, 0600); err != nil {
		t.Fatal(err)
	}
	fake := &fakeRunner{listed: true, listOutput: piPackage, doctorCode: 1}
	_, err := pi(root, backup, fake)
	if err == nil || !strings.Contains(err.Error(), "doctor failed") {
		t.Fatalf("error = %v", err)
	}
	backups, globErr := filepath.Glob(filepath.Join(backup, "pi-settings-*.json"))
	if globErr != nil || len(backups) != 1 {
		t.Fatalf("backup missing after doctor failure: %v, %v", backups, globErr)
	}
	content, readErr := os.ReadFile(backups[0])
	if readErr != nil || string(content) != string(original) {
		t.Fatalf("backup content=%q, err=%v", content, readErr)
	}
}

func TestHasPackageRequiresExactPinnedVersion(t *testing.T) {
	for _, output := range []string{"", "npm:pi-subagents@0.64.0", "npm:pi-subagents@0.65.0-extra", "npm:pi-subagents@0.65.0x"} {
		if hasPackage(output) {
			t.Errorf("unexpected package match for %q", output)
		}
	}
	if !hasPackage("- npm:pi-subagents@0.65.0 (installed)\n") {
		t.Fatal("exact pin was not detected")
	}
}

func TestSanitizeDiagnosticRedactsSecretsAndBoundsOutput(t *testing.T) {
	got := sanitizeDiagnostic("token=top-secret\nauthorization: Bearer bearer-value extra")
	if strings.Contains(got, "top-secret") || strings.Contains(got, "bearer-value") || strings.Contains(got, "extra") || !strings.Contains(got, "[redacted]") {
		t.Fatalf("diagnostic was not sanitized: %q", got)
	}
	if got := sanitizeDiagnostic(strings.Repeat("x", 5000)); len(got) > 4096 {
		t.Fatalf("diagnostic exceeds limit: %d", len(got))
	}
}

func TestPiEnvironmentUsesExplicitRootAndDropsUnsafeOverrides(t *testing.T) {
	t.Setenv("PI_CODING_AGENT_DIR", "/untrusted/pi")
	t.Setenv("PI_BINARY", "/untrusted/pi-binary")
	t.Setenv("SECRET_TOKEN", "must-not-be-forwarded")
	environment := piEnvironment("/trusted/pi")
	values := make(map[string]string, len(environment))
	for _, entry := range environment {
		key, value, found := strings.Cut(entry, "=")
		if found {
			values[key] = value
		}
	}
	if values["PI_CODING_AGENT_DIR"] != "/trusted/pi" {
		t.Fatalf("Pi root override was not replaced: %#v", values)
	}
	if _, exists := values["PI_BINARY"]; exists {
		t.Fatalf("unsafe executable override was forwarded: %#v", values)
	}
	if _, exists := values["SECRET_TOKEN"]; exists {
		t.Fatalf("ambient secret was forwarded: %#v", values)
	}
}
