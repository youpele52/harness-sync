package plan

import (
	"fmt"
	"os"
	"path/filepath"

	"harness-sync/internal/securefs"
	"harness-sync/internal/skillcopy"
	"harness-sync/internal/state"
)

// ObserveDestination collects a no-follow point-in-time observation under an
// already trusted root. It never adopts a matching object. Persisted ownership
// provenance, all-root overlap checks, locking and revalidation remain required.
// copyExpected only describes a previously validated ownership record; it does
// not turn an unowned file into an owned copy.
func ObserveDestination(root *os.Root, relative string, copyExpected bool) (ObservedOutput, error) {
	parent, err := securefs.OpenParentNoFollow(root, relative)
	if err != nil {
		return ObservedOutput{}, err
	}
	defer parent.Close()
	observed, err := parent.Observe()
	if err != nil {
		return ObservedOutput{}, err
	}
	if observed.Kind == "absent" {
		return ObservedOutput{}, nil
	}
	destination := filepath.Join(root.Name(), filepath.FromSlash(relative))
	entry := state.OwnedEntry{Destination: destination, Kind: observed.Kind, Identity: observed.Identity}
	switch observed.Kind {
	case "link":
		if observed.LinkTarget == "" {
			return ObservedOutput{}, fmt.Errorf("empty link target")
		}
		if filepath.IsAbs(observed.LinkTarget) {
			entry.Target = filepath.Clean(observed.LinkTarget)
		} else {
			entry.Target = filepath.Clean(filepath.Join(filepath.Dir(destination), observed.LinkTarget))
		}
	case "file":
		if copyExpected {
			entry.Kind = "copy"
		}
		entry.ContentSHA256 = observed.ContentSHA256
	case "directory", "other", "reparse":
		// Unknown objects cannot match an owned file or link and must conflict.
	default:
		return ObservedOutput{}, fmt.Errorf("unsupported observation kind %q", observed.Kind)
	}
	return ObservedOutput{Exists: true, Object: entry}, nil
}

func observeScopedOutput(root *os.Root, relative string, ownedCopy bool, scopes []TargetOutputScope) (ObservedOutput, error) {
	if !ownedCopy {
		return ObserveDestination(root, relative, false)
	}
	path := filepath.Join(root.Name(), filepath.FromSlash(relative))
	scope := outputScope(path, "copy", scopes)
	if scope == nil || scope.Artifact != "skill" {
		return ObserveDestination(root, relative, true)
	}
	item, err := ObserveDestination(root, relative, false)
	if err != nil || item.Object.Kind != "directory" {
		return item, err
	}
	item.Object.Kind = "copy"
	item.Object.ContentSHA256, err = skillcopy.Digest(path)
	return item, err
}
