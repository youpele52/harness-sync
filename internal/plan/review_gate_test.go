package plan

import "testing"

func TestReviewedPlanGateBlocksEmptyOperationList(t *testing.T) {
	preview := IntentPreview{RequiresReviewedPlan: true}
	if operations, err := preview.ReadyOperations(); err == nil || len(operations) != 0 {
		t.Fatal("review-required inspection released operations")
	}
	inspection := TargetInspection{ReadyForApply: true, Intents: preview}
	if directories, err := inspection.ReadyDirectories(); err == nil || len(directories) != 0 {
		t.Fatal("review-required inspection released directories")
	}
}
