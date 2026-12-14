package plan

import (
	"encoding/hex"
	"fmt"
	"strings"

	"harness-sync/internal/state"
)

// ValidateSourceSwitch checks a recomputed plan ID and reviewed switch intent.
// It does not acquire a lock, mutate preferences, or advance last-applied
// source; the coordinator must call it under the mutation lock and commit the
// last-applied source only with the final manifest. rootsVerifiedSame may be
// true only after every resolved source-root identity is independently checked;
// unknown or changed identities require a reviewed plan.
func ValidateSourceSwitch(lastApplied, selected string, rootsVerifiedSame bool, reviewedID, recomputedID string) error {
	if _, err := state.ResolveSource(state.Preference{Version: 1, Source: selected}, ""); err != nil {
		return fmt.Errorf("invalid selected source: %w", err)
	}
	if lastApplied != "" {
		if _, err := state.ResolveSource(state.Preference{Version: 1, Source: lastApplied}, ""); err != nil {
			return fmt.Errorf("invalid last-applied source: %w", err)
		}
	}
	if !validPlanID(recomputedID) {
		return fmt.Errorf("invalid recomputed plan ID")
	}
	switching := lastApplied != "" && (lastApplied != selected || !rootsVerifiedSame)
	if switching && reviewedID == "" {
		return fmt.Errorf("source switch requires a reviewed plan ID")
	}
	if reviewedID != "" {
		if !validPlanID(reviewedID) {
			return fmt.Errorf("invalid reviewed plan ID")
		}
		if reviewedID != recomputedID {
			return fmt.Errorf("reviewed plan is stale; preview and authorize again")
		}
	}
	return nil
}

func validPlanID(value string) bool {
	if len(value) != 64 || strings.ToLower(value) != value {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}
