package plan

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"harness-sync/internal/securefs"
)

type snapshotRoot struct{ original, canonical string }

// SnapshotSources combines source trees using resolved paths. It is an
// observation and must be recomputed under lock before any guarded write.
func SnapshotSources(roots []string) ([]Entry, error) {
	entries, _, err := snapshotSources(roots, false)
	return entries, err
}

// SnapshotSourcesWithIdentities binds each distinct root's identity to the
// same pinned root used for its snapshot. It does not authorize promotion.
func SnapshotSourcesWithIdentities(roots []string) ([]Entry, []Entry, error) {
	return snapshotSources(roots, true)
}

func snapshotSources(roots []string, withIdentities bool) ([]Entry, []Entry, error) {
	resolved, err := resolveSnapshotRoots(roots)
	if err != nil {
		return nil, nil, err
	}
	combined, identities := []Entry{}, []Entry{}
	observed := map[string]string{}
	for _, root := range resolved {
		var entries []Entry
		if withIdentities {
			var identity string
			entries, identity, err = SnapshotSourceWithIdentity(root.original)
			if err == nil {
				identities = append(identities, Entry{Path: root.canonical, Value: identity})
			}
		} else {
			entries, err = SnapshotSource(root.original)
		}
		if err != nil {
			return nil, nil, err
		}
		current, err := ResolvePath(root.original)
		if err != nil || current != root.canonical {
			return nil, nil, fmt.Errorf("source root alias changed during snapshot: %s", root.original)
		}
		for _, entry := range entries {
			entry.Path = filepath.Join(root.canonical, filepath.FromSlash(entry.Path))
			if previous, exists := observed[entry.Path]; exists {
				if previous != entry.Value {
					return nil, nil, fmt.Errorf("shared source changed between observations: %s", entry.Path)
				}
				continue
			}
			observed[entry.Path] = entry.Value
			combined = append(combined, entry)
		}
	}
	if withIdentities {
		for i, root := range resolved {
			pinned, err := os.OpenRoot(root.original)
			if err != nil {
				return nil, nil, err
			}
			identity, identityErr := securefs.RootIdentity(pinned)
			pinned.Close()
			if identityErr != nil {
				return nil, nil, fmt.Errorf("cannot revalidate source root identity %s: %w", root.original, identityErr)
			}
			if identity != identities[i].Value {
				return nil, nil, fmt.Errorf("source root identity changed during combined snapshot: %s", root.original)
			}
		}
	}
	combined, err = canonicalEntries(combined)
	if err != nil {
		return nil, nil, err
	}
	identities, err = canonicalEntries(identities)
	if err != nil {
		return nil, nil, err
	}
	return combined, identities, nil
}

func resolveSnapshotRoots(roots []string) ([]snapshotRoot, error) {
	if len(roots) == 0 {
		return nil, fmt.Errorf("at least one source root is required")
	}
	resolved := make([]snapshotRoot, 0, len(roots))
	seen := map[string]int{}
	for _, root := range roots {
		if root == "" || !filepath.IsAbs(root) || filepath.Clean(root) != root {
			return nil, fmt.Errorf("source root must be clean and absolute")
		}
		info, err := os.Lstat(root)
		if err != nil {
			return nil, fmt.Errorf("inspect source root %s: %w", root, err)
		}
		if !info.IsDir() {
			return nil, fmt.Errorf("source root must be a real directory: %s", root)
		}
		canonical, err := ResolvePath(root)
		if err != nil {
			return nil, err
		}
		key := targetPathKey(canonical)
		if index, exists := seen[key]; exists {
			previous := resolved[index]
			if previous.canonical != canonical {
				prior, priorErr := os.Stat(previous.canonical)
				current, currentErr := os.Stat(canonical)
				if priorErr != nil || currentErr != nil || !os.SameFile(prior, current) {
					return nil, fmt.Errorf("ambiguous case-variant source roots")
				}
			}
			if canonical < previous.canonical || (canonical == previous.canonical && root < previous.original) {
				resolved[index] = snapshotRoot{original: root, canonical: canonical}
			}
			continue
		}
		seen[key] = len(resolved)
		resolved = append(resolved, snapshotRoot{original: root, canonical: canonical})
	}
	sort.Slice(resolved, func(i, j int) bool { return resolved[i].canonical < resolved[j].canonical })
	return resolved, nil
}
