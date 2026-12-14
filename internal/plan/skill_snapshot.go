package plan

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"harness-sync/internal/securefs"
)

// SkillSnapshot covers selected directories and supporting assets only. It is
// deliberately not an approval ID: native discovery and ownership are separate.
type SkillSnapshot struct {
	Count   int    `json:"skills"`
	Entries int    `json:"entries"`
	Bytes   int64  `json:"bytes"`
	Digest  string `json:"sha256"`
}

const (
	maxSkillEntries = 32768
	maxSkillBytes   = 256 << 20
	maxSkillDepth   = 64
)

type snapshotBudget struct {
	remaining int
	bytes     int64
}

// SnapshotSkills hashes each portable tree once per inspection, independent of
// destination count. All descendants use pinned no-follow reads. Never walk the
// entire configuration root: it can include unrelated state and credentials.
func SnapshotSkills(skills string, names []string) (*SkillSnapshot, error) {
	if len(names) == 0 {
		return nil, nil
	}
	if !filepath.IsAbs(skills) || filepath.Clean(skills) != skills {
		return nil, fmt.Errorf("invalid skills root")
	}
	root, err := securefs.OpenRoot(skills)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	identity, err := securefs.RootIdentity(root)
	if err != nil {
		return nil, err
	}
	budget := snapshotBudget{remaining: maxSkillEntries, bytes: maxSkillBytes}
	ordered := slices.Clone(names)
	sort.Strings(ordered)
	h := sha256.New()
	enc := json.NewEncoder(h)
	if err := enc.Encode(identity); err != nil {
		return nil, err
	}
	for i, name := range ordered {
		if !portableName.MatchString(name) || i > 0 && ordered[i-1] == name {
			return nil, fmt.Errorf("invalid or duplicate skill %q", name)
		}
		var tree []Entry
		if err := snapshotDirectory(root, name, &tree, &budget); err != nil {
			return nil, fmt.Errorf("skill %q: %w", name, err)
		}
		hasDefinition := false
		for _, e := range tree {
			if e.Path == name+"/SKILL.md" && strings.HasPrefix(e.Value, "file:") {
				hasDefinition = true
			}
		}
		if !hasDefinition {
			return nil, fmt.Errorf("missing skill definition for %q", name)
		}
		if err := enc.Encode(tree); err != nil {
			return nil, err
		}
	}
	after, err := securefs.RootIdentity(root)
	if err != nil || identity != after {
		return nil, fmt.Errorf("skills root changed during snapshot")
	}
	return &SkillSnapshot{Count: len(names), Entries: maxSkillEntries - budget.remaining, Bytes: maxSkillBytes - budget.bytes, Digest: fmt.Sprintf("%x", h.Sum(nil))}, nil
}
