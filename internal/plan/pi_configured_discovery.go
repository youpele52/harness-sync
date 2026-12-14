package plan

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"harness-sync/internal/pathcheck"
	"harness-sync/internal/securefs"
)

type PiConfiguredDiscovery struct {
	Path           string `json:"path"`
	ResolvedPath   string `json:"resolved_path"`
	Status         string `json:"status"`
	Identity       string `json:"identity"`
	SnapshotSHA256 string `json:"snapshot_sha256"`
	Evidence       string `json:"evidence"`
}

// inspectPiConfiguredDiscovery observes only a configured local file or the
// direct entries and direct SKILL.md children of a directory. Other discovery
// forms remain unverified; no configured content is changed or adopted.
func inspectPiConfiguredDiscovery(path, resolved, sourceSkills, filteredView string) (PiConfiguredDiscovery, *IntentConflict, error) {
	result := PiConfiguredDiscovery{Path: path, ResolvedPath: resolved}
	info, err := os.Lstat(resolved)
	if os.IsNotExist(err) {
		if err := pathcheck.MissingAncestor(resolved); err != nil {
			return result, nil, err
		}
		if _, err := os.Lstat(resolved); !os.IsNotExist(err) {
			return result, nil, fmt.Errorf("configured Pi path changed while inspecting")
		}
		result.Status, result.Identity, result.SnapshotSHA256, result.Evidence = "absent", "absent", "absent", "configured path absent at the checked location; other discovery remains unverified"
		return result, nil, nil
	}
	if err != nil {
		return result, nil, err
	}
	if info.IsDir() {
		root, err := os.OpenRoot(resolved)
		if err != nil {
			return result, nil, err
		}
		defer root.Close()
		opened, err := root.Stat(".")
		if err != nil || !os.SameFile(info, opened) {
			return result, nil, fmt.Errorf("configured Pi directory changed while opening")
		}
		identity, err := securefs.RootIdentity(root)
		if err != nil {
			return result, nil, err
		}
		fingerprint, conflict, err := inspectPiSharedAliases(root, sourceSkills, filteredView)
		if err != nil || conflict != nil {
			return result, conflict, err
		}
		after, err := securefs.RootIdentity(root)
		if err != nil || after != identity {
			return result, nil, fmt.Errorf("configured Pi directory changed while inspecting")
		}
		result.Status, result.Identity, result.SnapshotSHA256, result.Evidence = "directory", identity, fingerprint, "direct entries and direct SKILL.md files inspected; recursive discovery remains unverified"
		return result, nil, nil
	}
	if !info.Mode().IsRegular() {
		return result, &IntentConflict{Target: "pi", Destination: resolved, Reason: "configured Pi discovery object is not a real file or directory"}, nil
	}
	parentPath, leaf := filepath.Dir(resolved), filepath.Base(resolved)
	root, err := os.OpenRoot(parentPath)
	if err != nil {
		return result, nil, err
	}
	defer root.Close()
	parent, err := securefs.OpenParentNoFollow(root, leaf)
	if err != nil {
		return result, nil, err
	}
	defer parent.Close()
	observed, err := parent.ObserveBounded(4194304)
	if err != nil {
		return result, nil, err
	}
	if observed.Kind != "file" || observed.HardLinkCount != 1 {
		return result, &IntentConflict{Target: "pi", Destination: resolved, Reason: "configured Pi discovery file is replaced or has an unverified hard-link count"}, nil
	}
	payload, err := json.Marshal(struct{ Identity, ContentSHA256 string }{observed.Identity, observed.ContentSHA256})
	if err != nil {
		return result, nil, err
	}
	sum := sha256.Sum256(payload)
	result.Status, result.Identity, result.SnapshotSHA256, result.Evidence = "file", observed.Identity, fmt.Sprintf("%x", sum), "configured regular file identity and content observed; native recognition remains unverified"
	return result, nil, nil
}
