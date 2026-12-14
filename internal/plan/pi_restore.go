package plan

import "harness-sync/internal/securefs"

type PiRestoreEvidence struct {
	Backup          PiBackupEvidence
	AppliedIdentity string
	AppliedSHA256   string
	ReviewedPlanID  string
	CurrentPlanID   string
	ExplicitConsent bool
}

type PiRestorePreview struct {
	Status        string `json:"status"`
	Reason        string `json:"reason"`
	SettingsPath  string `json:"settings_path"`
	BackupPath    string `json:"backup_path"`
	ReadyForApply bool   `json:"ready_for_apply"`
}

// PreviewPiRestore does not mutate or authorize a restore. The caller must
// verify journal, manifest, backup provenance and observations under lock.
func PreviewPiRestore(e PiRestoreEvidence, current, backup securefs.Observation) (PiRestorePreview, error) {
	result := PiRestorePreview{Status: "conflict", SettingsPath: e.Backup.SettingsPath, BackupPath: e.Backup.BackupPath}
	if err := validatePiBackupObject(e.Backup, backup); err != nil {
		result.Reason = err.Error()
		return result, nil
	}
	if !validApprovalHash(e.ReviewedPlanID) || e.ReviewedPlanID != e.CurrentPlanID {
		result.Reason = "reviewed restore plan is missing or stale"
		return result, nil
	}
	if e.AppliedIdentity == "" || e.AppliedIdentity == e.Backup.SettingsIdentity || e.AppliedIdentity == e.Backup.BackupIdentity || !validApprovalHash(e.AppliedSHA256) {
		result.Reason = "applied settings identity or hash is invalid"
		return result, nil
	}
	if current.Kind != "file" || current.Identity != e.AppliedIdentity || current.ContentSHA256 != e.AppliedSHA256 {
		result.Reason = "current settings differ from the verified applied state; user changes are preserved"
		return result, nil
	}
	if !e.ExplicitConsent {
		result.Status, result.Reason = "consent_required", "restore requires separate explicit consent; no settings will be changed"
		return result, nil
	}
	result.Status = "candidate"
	result.Reason = "candidate only; locked revalidation, durable journal, safe publication and final verification remain required"
	return result, nil
}
