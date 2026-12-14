package plan

import (
	"fmt"
	"os"
	"path/filepath"

	"harness-sync/internal/pathcheck"
	"harness-sync/internal/securefs"
)

type PiSharedDiscovery struct {
	Path           string `json:"path"`
	ResolvedPath   string `json:"resolved_path,omitempty"`
	Status         string `json:"status"`
	Identity       string `json:"identity,omitempty"`
	SnapshotSHA256 string `json:"snapshot_sha256,omitempty"`
	Evidence       string `json:"evidence"`
}

// A separate configured view cannot hide content from Pi's documented shared
// user skill-discovery root. This is not a native-recognition check.
func piSharedRootExposure(sourceSkills, piRoot, filteredView string) (PiSharedDiscovery, *IntentConflict) {
	evidence := PiSharedDiscovery{Status: "unknown", Evidence: "shared user skill root could not be verified"}
	conflict := func(reason string) (PiSharedDiscovery, *IntentConflict) {
		return evidence, &IntentConflict{Target: "pi", Destination: piRoot, Reason: reason}
	}
	home, err := os.UserHomeDir()
	if err != nil || !filepath.IsAbs(home) {
		return conflict("Pi shared user skill root cannot be resolved; excluded-skill exposure cannot be ruled out")
	}
	shared := filepath.Join(home, ".agents", "skills")
	evidence.Path = shared
	resolved, err := ResolvePath(shared)
	if err != nil {
		return conflict("Pi shared user skill root alias cannot be resolved: " + err.Error())
	}
	evidence.ResolvedPath = resolved
	if err := CheckOverlap(sourceSkills, []string{shared}); err != nil {
		return evidence, &IntentConflict{Target: "pi", Destination: shared, Reason: fmt.Sprintf("Pi's documented shared skill discovery may expose excluded or uninspected source skills: %v", err)}
	}
	info, err := os.Lstat(shared)
	if os.IsNotExist(err) {
		if err := pathcheck.MissingAncestor(shared); err != nil {
			return conflict("Pi shared user skill root absence cannot be verified: " + err.Error())
		}
		if _, err := os.Lstat(shared); !os.IsNotExist(err) {
			return conflict("Pi shared user skill root changed during inspection")
		}
		after, err := ResolvePath(shared)
		if err != nil || after != resolved {
			return conflict("Pi shared user skill root alias changed during inspection")
		}
		evidence.Status, evidence.Identity, evidence.SnapshotSHA256, evidence.Evidence = "absent", "absent", "absent", "shared user skill directory absent in the checked location; native behavior remains unverified"
		return evidence, nil
	}
	if err != nil || !info.IsDir() {
		return conflict("Pi shared user skill root is inaccessible or not a real directory")
	}
	root, err := os.OpenRoot(shared)
	if err != nil {
		return conflict("Pi shared user skill root cannot be opened")
	}
	defer root.Close()
	opened, err := root.Stat(".")
	if err != nil || !os.SameFile(info, opened) {
		return conflict("Pi shared user skill root changed while opening")
	}
	identity, err := securefs.RootIdentity(root)
	if err != nil {
		return conflict("Pi shared user skill root identity cannot be verified: " + err.Error())
	}
	snapshot, aliasConflict, err := inspectPiSharedAliases(root, sourceSkills, filteredView)
	if err != nil {
		return conflict("Pi shared user skill aliases cannot be inspected: " + err.Error())
	}
	if aliasConflict != nil {
		return evidence, aliasConflict
	}
	evidence.SnapshotSHA256 = snapshot
	after, err := ResolvePath(shared)
	if err != nil || after != resolved {
		return conflict("Pi shared user skill root alias changed during inspection")
	}
	rechecked, err := securefs.RootIdentity(root)
	if err != nil || rechecked != identity {
		return conflict("Pi shared user skill root identity changed during inspection")
	}
	evidence.Status, evidence.Identity, evidence.Evidence = "present", identity, "shared user skill directory identity, direct entries and direct SKILL.md files observed; recursive, package and project discovery and native behavior remain unverified"
	return evidence, nil
}
