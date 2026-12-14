package plan

import "testing"

func TestDecideRecoveryFailsClosed(t *testing.T) {
	cases := []struct {
		name     string
		evidence RecoveryEvidence
		want     RecoveryDecision
	}{
		{"pre-write", RecoveryEvidence{Operation: "create", PreStateMatches: true}, RecoveryRetry},
		{"same-payload-foreign", RecoveryEvidence{Operation: "create", ResultMatches: true}, RecoveryConflict},
		{"identity-without-durable-evidence", RecoveryEvidence{Operation: "replace", InstalledIdentityKnown: true, InstalledIdentityMatch: true, ResultMatches: true}, RecoveryConflict},
		{"staged-evidence-before-completion", RecoveryEvidence{Operation: "create", StagedEvidenceDurable: true, InstalledIdentityKnown: true, InstalledIdentityMatch: true, ResultMatches: true}, RecoveryRecognize},
		{"staged-prestate-intact", RecoveryEvidence{Operation: "create", PreStateMatches: true, StagedEvidenceDurable: true, StagedObjectMatches: true}, RecoveryRetry},
		{"staged-prestate-with-foreign-stage", RecoveryEvidence{Operation: "create", PreStateMatches: true, StagedEvidenceDurable: true}, RecoveryConflict},
		{"durable-exact-object", RecoveryEvidence{Operation: "create", CompletionDurable: true, StagedEvidenceDurable: true, InstalledIdentityKnown: true, InstalledIdentityMatch: true, ResultMatches: true}, RecoveryRecognize},
		{"foreign-replacement", RecoveryEvidence{Operation: "create", CompletionDurable: true, StagedEvidenceDurable: true, InstalledIdentityKnown: true, ResultMatches: true}, RecoveryConflict},
		{"uncertain-delete", RecoveryEvidence{Operation: "delete", CompletionDurable: true, ResultMatches: true}, RecoveryConflict},
		{"committed-verified-delete", RecoveryEvidence{Operation: "delete", ManifestCommitted: true, ResultMatches: true}, RecoveryFinalize},
		{"committed-drift", RecoveryEvidence{Operation: "create", ManifestCommitted: true}, RecoveryConflict},
		{"committed-same-content-foreign", RecoveryEvidence{Operation: "create", ManifestCommitted: true, ResultMatches: true, InstalledIdentityKnown: true}, RecoveryConflict},
		{"committed-exact-object", RecoveryEvidence{Operation: "create", ManifestCommitted: true, ResultMatches: true, InstalledIdentityKnown: true, InstalledIdentityMatch: true}, RecoveryFinalize},
		{"unknown-operation", RecoveryEvidence{Operation: "unknown", PreStateMatches: true}, RecoveryConflict},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := DecideRecovery(tc.evidence); got != tc.want {
				t.Fatalf("got %s want %s", got, tc.want)
			}
		})
	}
}
