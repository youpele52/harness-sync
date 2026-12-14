package transaction

import (
	"encoding/json"
	"fmt"
	"regexp"

	"harness-sync/internal/plan"
	"harness-sync/internal/state"
)

var targetName = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

func validateRequest(request Request) (state.Journal, map[string][]string, error) {
	if request.Workers < 1 || request.NextGeneration == "" || request.NextGeneration == "absent" || request.NextGeneration == request.Journal.ManifestGeneration {
		return state.Journal{}, nil, fmt.Errorf("invalid worker count or next manifest generation")
	}
	id, err := plan.ApprovalID(request.Input)
	if err != nil || id != request.ReviewedPlanID || id != request.Journal.PlanID {
		return state.Journal{}, nil, fmt.Errorf("reviewed plan does not match transaction input")
	}
	if request.Input.ManifestGeneration != request.Journal.ManifestGeneration {
		return state.Journal{}, nil, fmt.Errorf("manifest precondition differs from plan")
	}
	data, err := json.Marshal(request.Journal)
	if err != nil {
		return state.Journal{}, nil, err
	}
	journal, err := state.ParseJournal(data)
	if err != nil {
		return state.Journal{}, nil, err
	}
	if _, err := state.CheckJournalCapacity(journal); err != nil {
		return state.Journal{}, nil, fmt.Errorf("journal capacity preflight: %w", err)
	}
	if journal.Version != 2 {
		return state.Journal{}, nil, fmt.Errorf("new transactions require a v2 journal intent")
	}
	if journal.ManifestSHA256 != "" {
		return state.Journal{}, nil, fmt.Errorf("new transaction contains manifest completion evidence")
	}
	approved := map[string]plan.ApprovedOperation{}
	for _, operation := range request.Input.Operations {
		approved[operation.ID] = operation
	}
	if len(approved) != len(journal.Operations) {
		return state.Journal{}, nil, fmt.Errorf("journal operations are not fully bound to reviewed plan")
	}
	indices := map[string]int{}
	for index, operation := range journal.Operations {
		if operation.StageEvidenceRecorded || operation.StagedIdentity != "" || operation.CompletionRecorded {
			return state.Journal{}, nil, fmt.Errorf("new transaction contains completion evidence")
		}
		bound, exists := approved[operation.ID]
		if !exists || bound.Destination != operation.Destination || bound.Action != operation.Action || bound.Kind != operation.Kind || bound.Precondition != operation.Precondition || bound.Desired != operation.Desired || bound.StageName != operation.StageName {
			return state.Journal{}, nil, fmt.Errorf("journal operation differs from reviewed intent")
		}
		indices[operation.ID] = index
	}
	groups := map[string][]string{}
	seen := map[string]bool{}
	last := map[string]int{}
	for _, item := range request.Work {
		if item.Target == "pi" && request.Input.PiSkillView == nil {
			return state.Journal{}, nil, fmt.Errorf("Pi work requires a bound Pi view")
		}
		index, exists := indices[item.OperationID]
		if !targetName.MatchString(item.Target) || !exists || seen[item.OperationID] {
			return state.Journal{}, nil, fmt.Errorf("invalid or duplicate target work")
		}
		bound := approved[item.OperationID]
		if bound.Target != item.Target || bound.Sequence != len(groups[item.Target]) {
			return state.Journal{}, nil, fmt.Errorf("target work differs from reviewed sequence")
		}
		if previous, exists := last[item.Target]; exists && index <= previous {
			return state.Journal{}, nil, fmt.Errorf("target operation order differs from journal")
		}
		last[item.Target], seen[item.OperationID] = index, true
		groups[item.Target] = append(groups[item.Target], item.OperationID)
	}
	if len(seen) != len(journal.Operations) {
		return state.Journal{}, nil, fmt.Errorf("journal operations lack target work")
	}
	if len(request.SourceRoots) == 0 {
		return state.Journal{}, nil, fmt.Errorf("source identities are required")
	}
	expectedRoots := map[string]string{request.Input.SourceRoot: request.Input.SourceRootIdentity}
	for _, root := range request.Input.SourceRoots {
		if _, exists := expectedRoots[root.Path]; exists {
			return state.Journal{}, nil, fmt.Errorf("duplicate reviewed source root")
		}
		expectedRoots[root.Path] = root.Value
	}
	if len(request.SourceRoots) != len(expectedRoots) {
		return state.Journal{}, nil, fmt.Errorf("manifest source roots differ from reviewed plan")
	}
	for _, root := range request.SourceRoots {
		if identity, exists := expectedRoots[root.Path]; !exists || root.Identity != identity {
			return state.Journal{}, nil, fmt.Errorf("source root identity is not bound to the plan")
		}
	}
	skeleton := state.Manifest{ManagedBy: "harness-sync", Version: 1, Generation: request.NextGeneration, LastTransaction: journal.Transaction, LastAppliedSource: request.Input.Source, LastAppliedRoots: request.SourceRoots, Entries: []state.OwnedEntry{}}
	encoded, err := json.Marshal(skeleton)
	if err != nil {
		return state.Journal{}, nil, err
	}
	if _, err := state.ParseManifest(encoded); err != nil {
		return state.Journal{}, nil, err
	}
	if request.Input.PiSkillView != nil {
		for _, operation := range journal.Operations {
			if operation.Destination == request.Input.PiSkillView.SettingsPath {
				return state.Journal{}, nil, fmt.Errorf("Pi settings writes require durable backup journaling, which is not implemented")
			}
		}
	}
	return journal, groups, nil
}
