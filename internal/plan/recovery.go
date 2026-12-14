package plan

// RecoveryEvidence must come from a validated durable journal, independently
// verified filesystem preconditions, and a verified manifest transaction.
// Payload or link-target equality by itself is never provenance.
type RecoveryEvidence struct {
	Operation              string
	PreStateMatches        bool
	CompletionDurable      bool
	StagedEvidenceDurable  bool
	StagedObjectMatches    bool
	InstalledIdentityKnown bool
	InstalledIdentityMatch bool
	ResultMatches          bool
	ManifestCommitted      bool
}

type RecoveryDecision string

const (
	RecoveryRetry     RecoveryDecision = "retry"
	RecoveryRecognize RecoveryDecision = "recognize"
	RecoveryFinalize  RecoveryDecision = "finalize"
	RecoveryConflict  RecoveryDecision = "conflict"
)

// DecideRecovery is deliberately conservative. Deletes cannot be recognized
// solely from a missing path; only an already committed and verified manifest
// transaction can establish a completed deletion here. This pure decision
// function does not read or update a journal, filesystem, lock or manifest.
func DecideRecovery(e RecoveryEvidence) RecoveryDecision {
	if e.Operation != "create" && e.Operation != "replace" && e.Operation != "delete" {
		return RecoveryConflict
	}
	if e.ManifestCommitted {
		if e.ResultMatches && (e.Operation == "delete" || (e.InstalledIdentityKnown && e.InstalledIdentityMatch)) {
			return RecoveryFinalize
		}
		return RecoveryConflict
	}
	if !e.CompletionDurable && e.PreStateMatches && (!e.StagedEvidenceDurable || e.StagedObjectMatches) {
		return RecoveryRetry
	}
	if e.Operation != "delete" && e.StagedEvidenceDurable && e.InstalledIdentityKnown && e.InstalledIdentityMatch && e.ResultMatches {
		return RecoveryRecognize
	}
	return RecoveryConflict
}
