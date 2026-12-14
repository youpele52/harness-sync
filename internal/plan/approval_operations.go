package plan

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"harness-sync/internal/state"
)

// ApprovedOperation binds the complete immutable journal intent to a target
// and per-target execution sequence. It is not authorization by itself.
type ApprovedOperation struct {
	Target       string                    `json:"target"`
	Sequence     int                       `json:"sequence"`
	ID           string                    `json:"id"`
	Destination  string                    `json:"destination"`
	Action       string                    `json:"action"`
	Kind         string                    `json:"kind"`
	Precondition state.JournalPrecondition `json:"precondition"`
	Desired      string                    `json:"desired"`
	StageName    string                    `json:"stage_name"`
}

func canonicalApprovedOperations(operations []ApprovedOperation, destinations []Entry) ([]ApprovedOperation, error) {
	result := append([]ApprovedOperation{}, operations...)
	sort.Slice(result, func(i, j int) bool {
		if result[i].Target != result[j].Target {
			return result[i].Target < result[j].Target
		}
		return result[i].Sequence < result[j].Sequence
	})
	journal := state.Journal{Version: 1, Transaction: "approval-validation", PlanID: strings.Repeat("0", 64), ManifestGeneration: "absent", Operations: []state.JournalOperation{}}
	lastTarget, next := "", 0
	for _, op := range result {
		if !portableName.MatchString(op.Target) {
			return nil, fmt.Errorf("invalid approved operation target")
		}
		if op.Target != lastTarget {
			lastTarget, next = op.Target, 0
		}
		if op.Sequence != next {
			return nil, fmt.Errorf("approved target sequence is not contiguous")
		}
		next++
		covered := false
		for _, destination := range destinations {
			if contains(targetPathKey(destination.Path), targetPathKey(op.Destination)) {
				covered = true
				break
			}
		}
		if !covered {
			return nil, fmt.Errorf("approved operation is outside declared destinations")
		}
		journal.Operations = append(journal.Operations, state.JournalOperation{ID: op.ID, Destination: op.Destination, Action: op.Action, Kind: op.Kind, Precondition: op.Precondition, Desired: op.Desired, StageName: op.StageName})
	}
	byPath := append([]ApprovedOperation{}, result...)
	sort.Slice(byPath, func(i, j int) bool {
		return targetPathKey(byPath[i].Destination)+string(filepath.Separator) < targetPathKey(byPath[j].Destination)+string(filepath.Separator)
	})
	stack := []ApprovedOperation{}
	for _, current := range byPath {
		for len(stack) > 0 && !contains(targetPathKey(stack[len(stack)-1].Destination), targetPathKey(current.Destination)) {
			stack = stack[:len(stack)-1]
		}
		for _, ancestor := range stack {
			if ancestor.Target != current.Target {
				return nil, fmt.Errorf("independent target operations overlap")
			}
		}
		stack = append(stack, current)
	}
	data, err := json.Marshal(journal)
	if err != nil {
		return nil, err
	}
	if _, err := state.ParseJournal(data); err != nil {
		return nil, err
	}
	return result, nil
}
