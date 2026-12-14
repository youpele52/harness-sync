package plan

import (
	"path/filepath"
	"strings"
	"testing"

	"harness-sync/internal/state"
)

func TestApprovalIDBindsCompleteOperationIntent(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "target")
	op := ApprovedOperation{Target: "claude-code", Sequence: 0, ID: "agent", Destination: filepath.Join(target, "review.md"), Action: "create", Kind: "file", Precondition: state.JournalPrecondition{Kind: "absent"}, Desired: strings.Repeat("a", 64), StageName: ".harness-sync-stage-" + strings.Repeat("b", 32)}
	input := ApprovalInput{Source: "opencode", SourceRoot: filepath.Join(root, "source"), SourceRootIdentity: "fixture", ManifestGeneration: "absent", Destinations: []Entry{{Path: target, Value: "root-id"}}, Operations: []ApprovedOperation{op}}
	before, err := ApprovalID(input)
	if err != nil {
		t.Fatal(err)
	}
	input.Operations = append([]ApprovedOperation{}, input.Operations...)
	input.Operations[0].Desired = strings.Repeat("c", 64)
	after, err := ApprovalID(input)
	if err != nil || before == after {
		t.Fatalf("desired output not bound: %v", err)
	}
	input.Operations[0] = op
	input.Operations[0].Destination = filepath.Join(root, "foreign")
	if _, err := ApprovalID(input); err == nil {
		t.Fatal("operation outside destinations accepted")
	}
	input.Operations[0] = op
	input.Operations[0].Sequence = 1
	if _, err := ApprovalID(input); err == nil {
		t.Fatal("noncontiguous target sequence accepted")
	}
	parent := op
	parent.Kind, parent.Destination, parent.Desired = "directory", filepath.Join(target, "foo"), "directory"
	sibling := op
	sibling.ID, sibling.Target, sibling.Destination, sibling.StageName = "sibling", "codex", filepath.Join(target, "foo-bar"), ".harness-sync-stage-"+strings.Repeat("c", 32)
	child := op
	child.ID, child.Target, child.Destination, child.StageName = "child", "codex", filepath.Join(target, "foo", "child"), ".harness-sync-stage-"+strings.Repeat("d", 32)
	child.Sequence = 1
	input.Operations = []ApprovedOperation{parent, sibling, child}
	if _, err := ApprovalID(input); err == nil {
		t.Fatal("overlapping independent targets accepted")
	}
}
