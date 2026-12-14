//go:build darwin || linux

package plan

import (
	"os"
	"path/filepath"
	"testing"

	"harness-sync/internal/securefs"
)

func observePiBackupFixture(root *os.Root, relative string) (securefs.Observation, error) {
	parent, err := securefs.OpenParentNoFollow(root, relative)
	if err != nil {
		return securefs.Observation{}, err
	}
	defer parent.Close()
	return parent.Observe()
}

func TestPiBackupRequiresIndependentIdentityAndExactContent(t *testing.T) {
	base := t.TempDir()
	piRoot, stateRoot := filepath.Join(base, "pi"), filepath.Join(base, "state")
	for _, dir := range []string{piRoot, stateRoot} {
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	settingsPath, backupPath := filepath.Join(piRoot, "settings.json"), filepath.Join(stateRoot, "backup.json")
	for _, name := range []string{settingsPath, backupPath} {
		if err := os.WriteFile(name, []byte(`{"theme":"dark"}`), 0600); err != nil {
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
	settings, err := observePiBackupFixture(pi, "settings.json")
	if err != nil {
		t.Fatal(err)
	}
	backup, err := observePiBackupFixture(stateDir, "backup.json")
	if err != nil {
		t.Fatal(err)
	}
	evidence := PiBackupEvidence{StateRoot: stateRoot, SettingsPath: settingsPath, SettingsIdentity: settings.Identity, SettingsSHA256: settings.ContentSHA256, BackupPath: backupPath, BackupIdentity: backup.Identity, BackupSHA256: backup.ContentSHA256, Durable: true}
	if err := ValidatePiBackup(evidence, settings, backup); err != nil {
		t.Fatal(err)
	}
	uncommitted := evidence
	uncommitted.Durable = false
	if err := ValidatePiBackup(uncommitted, settings, backup); err == nil {
		t.Fatal("non-durable backup accepted")
	}
	foreign := backup
	foreign.Identity = "foreign"
	if err := ValidatePiBackup(evidence, settings, foreign); err == nil {
		t.Fatal("foreign replacement accepted")
	}
	sameIdentity := evidence
	sameIdentity.BackupIdentity = settings.Identity
	if err := ValidatePiBackup(sameIdentity, settings, settings); err == nil {
		t.Fatal("same identity accepted")
	}
	linkedPath := filepath.Join(stateRoot, "linked-backup")
	if err := os.Link(settingsPath, linkedPath); err != nil {
		t.Skipf("hard links unavailable: %v", err)
	}
	linked, err := observePiBackupFixture(stateDir, "linked-backup")
	if err != nil {
		t.Fatal(err)
	}
	hardlink := evidence
	hardlink.BackupPath, hardlink.BackupIdentity, hardlink.BackupSHA256 = linkedPath, linked.Identity, linked.ContentSHA256
	if err := ValidatePiBackup(hardlink, settings, linked); err == nil {
		t.Fatal("hard-linked backup accepted")
	}
	outside := evidence
	outside.BackupPath = filepath.Join(base, "outside")
	if err := ValidatePiBackup(outside, settings, backup); err == nil {
		t.Fatal("backup outside state accepted")
	}
}
