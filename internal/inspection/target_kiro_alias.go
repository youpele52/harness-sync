package inspection

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"harness-sync/internal/markdown"
	"harness-sync/internal/mdsource"
	"harness-sync/internal/plan"
	"harness-sync/internal/securefs"
	"harness-sync/internal/state"
)

// KiroProfiles records every directory member, but only reads profile files.
// A zero observation denotes a non-profile member, not permission to change it.
type KiroProfiles struct {
	Identity string
	Members  map[string]plan.ObservedOutput
}

func kiroKey(path string) string {
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		return strings.ToLower(path)
	}
	return path
}

// ScanKiroProfiles checks both native forms. On revalidation (paths nil) only
// identities and digests are needed: the caller compares with the parsed set.
func ScanKiroProfiles(dir string, paths []string) (KiroProfiles, []plan.IntentConflict, error) {
	snapshot := KiroProfiles{Members: make(map[string]plan.ObservedOutput)}
	root, err := securefs.OpenRoot(dir)
	if errors.Is(err, os.ErrNotExist) {
		return snapshot, nil, nil
	}
	if err != nil {
		return snapshot, nil, err
	}
	defer root.Close()
	snapshot.Identity, err = securefs.RootIdentity(root)
	if err != nil {
		return snapshot, nil, err
	}
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		return snapshot, nil, err
	}
	reserved := make(map[string]string, len(paths))
	for _, path := range paths {
		reserved[kiroKey(strings.TrimSuffix(filepath.Base(path), ".md"))] = path
	}
	var conflicts []plan.IntentConflict
	for _, entry := range entries {
		file := entry.Name()
		path := filepath.Join(dir, file)
		ext := filepath.Ext(file)
		if !strings.EqualFold(ext, ".json") && !strings.EqualFold(ext, ".md") {
			snapshot.Members[path] = plan.ObservedOutput{}
			continue
		}
		observed, name, err := kiroProfile(root, file, len(paths) != 0)
		if len(paths) == 0 {
			if err != nil {
				return snapshot, nil, fmt.Errorf("cannot verify Kiro profile: %s", path)
			}
			snapshot.Members[path] = observed
			continue
		}
		other := reserved[kiroKey(name)]
		if err != nil && other == "" {
			other = reserved[kiroKey(strings.TrimSuffix(file, ext))]
			if other == "" {
				other = paths[0]
			}
		}
		if err != nil || other != "" && other != path {
			conflicts = append(conflicts, plan.IntentConflict{Target: "kiro", Destination: path, Reason: "competing or unreadable Kiro profile; cannot safely publish or remove " + other})
			continue
		}
		reserved[kiroKey(name)] = path
		snapshot.Members[path] = observed
	}
	if id, err := securefs.RootIdentity(root); err != nil || id != snapshot.Identity {
		return snapshot, nil, fmt.Errorf("Kiro agent directory changed: %s", dir)
	}
	return snapshot, conflicts, nil
}

func kiroProfile(root *os.Root, file string, parse bool) (plan.ObservedOutput, string, error) {
	var observed plan.ObservedOutput
	parent, err := securefs.OpenParentNoFollow(root, file)
	if err != nil {
		return observed, "", err
	}
	defer parent.Close()
	const limit = 8 << 20
	item, err := parent.ObserveBounded(limit)
	if err != nil || item.Kind != "file" || item.HardLinkCount != 1 {
		return observed, "", fmt.Errorf("unsafe Kiro profile")
	}
	observed.Exists = true
	observed.Object = state.OwnedEntry{Destination: filepath.Join(root.Name(), file), Kind: "file", Identity: item.Identity, ContentSHA256: item.ContentSHA256}
	if !parse {
		return observed, "", nil
	}
	data, err := parent.ReadRegular(limit)
	if err != nil || fmt.Sprintf("%x", sha256.Sum256(data)) != item.ContentSHA256 {
		return observed, "", fmt.Errorf("Kiro profile changed")
	}
	if marker := markdown.MarkerTarget(data); marker != "" && marker != "kiro" {
		return observed, "", fmt.Errorf("conflicting Kiro profile marker")
	}
	name, err := mdsource.KiroAgentName(file, data)
	return observed, name, err
}

func inspectKiroAliases(targets []Target, desired []plan.DesiredOutput, report *plan.TargetInspection) error {
	for _, t := range targets {
		if t.Name != "kiro" {
			continue
		}
		_, dir, _, err := OutputPaths(t)
		if err != nil {
			return err
		}
		var paths []string
		for _, item := range desired {
			if item.Kind == "file" && filepath.Dir(item.Destination) == dir {
				paths = append(paths, item.Destination)
			}
		}
		for _, op := range report.Intents.Operations {
			if op.Kind == "file" && op.Action == "remove" && filepath.Dir(op.Destination) == dir {
				paths = append(paths, op.Destination)
			}
		}
		if len(paths) == 0 {
			continue
		}
		_, conflicts, err := ScanKiroProfiles(dir, paths)
		if err != nil {
			return err
		}
		report.Intents.Conflicts = append(report.Intents.Conflicts, conflicts...)
		report.Intents.Blocked = report.Intents.Blocked || len(conflicts) != 0
	}
	return nil
}
