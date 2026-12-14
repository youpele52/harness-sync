package inspection

import (
	"runtime"
	"sort"

	"harness-sync/internal/plan"
)

// Collect the union before dispatch. Unsupported operations are distinct from
// ownership conflicts and must not turn a clean read-only inspection into drift.
func publicationBlockers(result *plan.TargetInspection) []plan.PublicationBlocker {
	blockers := map[plan.PublicationBlocker]bool{}
	add := func(kind, action, reason string) {
		blockers[plan.PublicationBlocker{OS: runtime.GOOS, Kind: kind, Action: action, Reason: reason}] = true
	}
	add("state", "commit", "durable journal, manifest publication, cleanup and restart are not verified together")
	if len(result.Directories) > 0 {
		add("directory", "create", "parent identity and durable directory creation are not established")
	}
	for _, op := range result.Intents.Operations {
		reason := "no verified publication primitive for this object and action"
		switch op.Action {
		case "remove", "update":
			reason = "atomic comparison of destination identity during replacement or deletion is not established"
		case "create":
			if op.Kind == "file" {
				switch runtime.GOOS {
				case "darwin":
					reason = "a staged name can be replaced before publication; descriptor publication is unverified"
				case "linux":
					reason = "anonymous-file creation requires filesystem validation and durable recovery"
				case "windows":
					reason = "handle publication and directory durability require native verification"
				}
			}
			if op.Kind == "link" && runtime.GOOS == "windows" {
				reason = "link privileges and restricted-user copy fallback are not verified"
			}
		}
		add(op.Kind, op.Action, reason)
	}
	if s := result.PiSettings; s != nil && (s.Action == "insert" || s.Action == "replace") {
		add("pi_settings", s.Action, "durable settings backup and restart are not implemented")
	}
	out := make([]plan.PublicationBlocker, 0, len(blockers))
	for b := range blockers {
		out = append(out, b)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Kind != out[j].Kind {
			return out[i].Kind < out[j].Kind
		}
		return out[i].Action < out[j].Action
	})
	return out
}
