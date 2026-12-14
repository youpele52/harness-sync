package plan

import (
	"fmt"
	"path/filepath"
	"strings"

	"harness-sync/internal/securefs"
)

// PiBackupEvidence binds a prospective backup to a reviewed settings file.
// Durable must only be asserted after the journal and backup are synced.
type PiBackupEvidence struct {
	StateRoot        string
	SettingsPath     string
	SettingsIdentity string
	SettingsSHA256   string
	BackupPath       string
	BackupIdentity   string
	BackupSHA256     string
	Durable          bool
}

// ValidatePiBackup checks point-in-time no-follow observations. It cannot
// establish durability, ownership provenance, or authorization by itself.
func ValidatePiBackup(e PiBackupEvidence, settings, backup securefs.Observation) error {
	if err := validatePiBackupObject(e, backup); err != nil {
		return err
	}
	if settings.Kind != "file" || settings.Identity != e.SettingsIdentity || settings.ContentSHA256 != e.SettingsSHA256 {
		return fmt.Errorf("Pi settings changed since backup precondition")
	}
	return nil
}

func validatePiBackupObject(e PiBackupEvidence, backup securefs.Observation) error {
	if !filepath.IsAbs(e.StateRoot) || filepath.Clean(e.StateRoot) != e.StateRoot || !filepath.IsAbs(e.SettingsPath) || filepath.Clean(e.SettingsPath) != e.SettingsPath || !filepath.IsAbs(e.BackupPath) || filepath.Clean(e.BackupPath) != e.BackupPath {
		return fmt.Errorf("Pi state, settings, and backup paths must be clean and absolute")
	}
	relative, err := filepath.Rel(e.StateRoot, e.BackupPath)
	if err != nil || relative == "." || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return fmt.Errorf("Pi backup must be inside the state root")
	}
	if err := CheckOverlap(e.SettingsPath, []string{e.StateRoot}); err != nil {
		return err
	}
	stateResolved, err := ResolvePath(e.StateRoot)
	if err != nil {
		return err
	}
	backupResolved, err := ResolvePath(e.BackupPath)
	if err != nil {
		return err
	}
	if !contains(targetPathKey(stateResolved), targetPathKey(backupResolved)) || targetPathKey(stateResolved) == targetPathKey(backupResolved) {
		return fmt.Errorf("Pi backup resolves outside the state root")
	}
	if !e.Durable || e.SettingsIdentity == "" || e.BackupIdentity == "" || e.SettingsIdentity == e.BackupIdentity || !validApprovalHash(e.SettingsSHA256) || e.BackupSHA256 != e.SettingsSHA256 {
		return fmt.Errorf("Pi backup evidence is incomplete or ambiguous")
	}
	if backup.Kind != "file" || backup.Identity != e.BackupIdentity || backup.ContentSHA256 != e.BackupSHA256 {
		return fmt.Errorf("Pi backup identity or content changed")
	}
	return nil
}
