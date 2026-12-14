//go:build darwin || linux

package plan

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPiRestorePreviewPreservesLaterUserEdits(t *testing.T) {
	base := t.TempDir()
	piRoot, stateRoot := filepath.Join(base, "pi"), filepath.Join(base, "state")
	for _, dir := range []string{piRoot, stateRoot} {
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	settingsPath, backupPath := filepath.Join(piRoot, "settings.json"), filepath.Join(stateRoot, "backup.json")
	original := []byte(`{"theme":"dark"}`)
	for _, file := range []string{settingsPath, backupPath} {
		if err := os.WriteFile(file, original, 0600); err != nil {
			t.Fatal(err)
		}
	}
	pi, err := os.OpenRoot(piRoot)
	if err != nil {
		t.Fatal(err)
	}
	defer pi.Close()
	stateDir, err := os.OpenRoot(stateRoot)
	if err != nil {
		t.Fatal(err)
	}
	defer stateDir.Close()
	before, err := observePiBackupFixture(pi, "settings.json")
	if err != nil {
		t.Fatal(err)
	}
	backup, err := observePiBackupFixture(stateDir, "backup.json")
	if err != nil {
		t.Fatal(err)
	}
	backupEvidence := PiBackupEvidence{StateRoot: stateRoot, SettingsPath: settingsPath, SettingsIdentity: before.Identity, SettingsSHA256: before.ContentSHA256, BackupPath: backupPath, BackupIdentity: backup.Identity, BackupSHA256: backup.ContentSHA256, Durable: true}
	staged := filepath.Join(piRoot, "fixture-staged")
	if err := os.WriteFile(staged, []byte(`{"theme":"dark","skills":["managed"]}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(staged, settingsPath); err != nil {
		t.Fatal(err)
	}
	applied, err := observePiBackupFixture(pi, "settings.json")
	if err != nil {
		t.Fatal(err)
	}
	evidence := PiRestoreEvidence{Backup: backupEvidence, AppliedIdentity: applied.Identity, AppliedSHA256: applied.ContentSHA256, ReviewedPlanID: strings.Repeat("a", 64), CurrentPlanID: strings.Repeat("a", 64)}
	preview, err := PreviewPiRestore(evidence, applied, backup)
	if err != nil || preview.Status != "consent_required" || preview.ReadyForApply {
		t.Fatalf("consent %+v: %v", preview, err)
	}
	evidence.ExplicitConsent = true
	stale := evidence
	stale.CurrentPlanID = strings.Repeat("b", 64)
	if preview, err := PreviewPiRestore(stale, applied, backup); err != nil || preview.Status != "conflict" {
		t.Fatalf("stale %+v: %v", preview, err)
	}
	preview, err = PreviewPiRestore(evidence, applied, backup)
	if err != nil || preview.Status != "candidate" || preview.ReadyForApply {
		t.Fatalf("candidate %+v: %v", preview, err)
	}
	changed := []byte(`{"theme":"light","skills":["managed"]}`)
	if err := os.WriteFile(settingsPath, changed, 0600); err != nil {
		t.Fatal(err)
	}
	current, err := observePiBackupFixture(pi, "settings.json")
	if err != nil {
		t.Fatal(err)
	}
	preview, err = PreviewPiRestore(evidence, current, backup)
	if err != nil || preview.Status != "conflict" {
		t.Fatalf("changed settings %+v: %v", preview, err)
	}
	if data, err := os.ReadFile(settingsPath); err != nil || string(data) != string(changed) {
		t.Fatalf("user change modified: %v", err)
	}
}
