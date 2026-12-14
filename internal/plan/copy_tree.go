package plan

import (
	"encoding/hex"
	"fmt"
	"io/fs"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

type CopyDirectoryCandidate struct {
	Source      string `json:"source"`
	Destination string `json:"destination"`
	Mode        uint32 `json:"source_mode"`
}

type CopyFileCandidate struct {
	Source        string `json:"source"`
	Destination   string `json:"destination"`
	Mode          uint32 `json:"source_mode"`
	ContentSHA256 string `json:"content_sha256"`
}

// CopyTreeCandidate is a non-authorizing source-derived description. Every
// destination requires separate ownership, no-follow, journal and native
// Windows capability validation before a copy fallback can be used.
type CopyTreeCandidate struct {
	Directories   []CopyDirectoryCandidate `json:"directories"`
	Files         []CopyFileCandidate      `json:"files"`
	ReadyForApply bool                     `json:"ready_for_apply"`
	Warning       string                   `json:"warning"`
}

func PlanWindowsCopyTree(sourceRoot, targetRoot string, snapshot []Entry) (CopyTreeCandidate, error) {
	result := CopyTreeCandidate{Directories: []CopyDirectoryCandidate{}, Files: []CopyFileCandidate{}, Warning: "copy fallback is not authorized; native Windows capability, ownership, ACL, journal and publication checks remain required"}
	if !filepath.IsAbs(sourceRoot) || filepath.Clean(sourceRoot) != sourceRoot || !filepath.IsAbs(targetRoot) || filepath.Clean(targetRoot) != targetRoot {
		return result, fmt.Errorf("copy roots must be clean and absolute")
	}
	if err := CheckOverlap(sourceRoot, []string{targetRoot}); err != nil {
		return result, err
	}
	sourceResolved, err := ResolvePath(sourceRoot)
	if err != nil {
		return result, err
	}
	targetResolved, err := ResolvePath(targetRoot)
	if err != nil {
		return result, err
	}
	a, b := strings.ToLower(sourceResolved), strings.ToLower(targetResolved)
	if contains(a, b) || contains(b, a) {
		return result, fmt.Errorf("Windows copy roots overlap or have ambiguous case")
	}
	types := map[string]string{}
	keys := map[string]bool{}
	for _, item := range snapshot {
		if !fs.ValidPath(item.Path) || strings.Contains(item.Path, `\`) {
			return result, fmt.Errorf("invalid source snapshot path %q", item.Path)
		}
		if item.Path != "." {
			for _, component := range strings.Split(item.Path, "/") {
				if !validWindowsCopyName(component) {
					return result, fmt.Errorf("unsupported Windows copy name %q", component)
				}
			}
		}
		key := strings.ToLower(item.Path)
		if keys[key] {
			return result, fmt.Errorf("duplicate or case-colliding copy path %q", item.Path)
		}
		keys[key] = true
		kind, mode, hash, err := parseCopySnapshotValue(item.Value)
		if err != nil {
			return result, err
		}
		types[item.Path] = kind
		source := filepath.Join(sourceRoot, filepath.FromSlash(item.Path))
		destination := filepath.Join(targetRoot, filepath.FromSlash(item.Path))
		if kind == "directory" {
			result.Directories = append(result.Directories, CopyDirectoryCandidate{Source: source, Destination: destination, Mode: mode})
		} else {
			result.Files = append(result.Files, CopyFileCandidate{Source: source, Destination: destination, Mode: mode, ContentSHA256: hash})
		}
	}
	if types["."] != "directory" {
		return result, fmt.Errorf("copy snapshot lacks a root directory")
	}
	for name := range types {
		if name == "." {
			continue
		}
		if types[path.Dir(name)] != "directory" {
			return result, fmt.Errorf("copy snapshot lacks parent directory for %q", name)
		}
	}
	sort.Slice(result.Directories, func(i, j int) bool {
		a, b := result.Directories[i].Destination, result.Directories[j].Destination
		ad, bd := strings.Count(a, string(filepath.Separator)), strings.Count(b, string(filepath.Separator))
		if ad != bd {
			return ad < bd
		}
		return a < b
	})
	sort.Slice(result.Files, func(i, j int) bool { return result.Files[i].Destination < result.Files[j].Destination })
	return result, nil
}

func parseCopySnapshotValue(value string) (string, uint32, string, error) {
	parts := strings.Split(value, ":")
	if len(parts) < 2 || (parts[0] != "directory" && parts[0] != "file") {
		return "", 0, "", fmt.Errorf("unsupported source snapshot entry")
	}
	mode, err := strconv.ParseUint(parts[1], 0, 32)
	if err != nil || mode > 0777 {
		return "", 0, "", fmt.Errorf("invalid source snapshot mode")
	}
	if parts[0] == "directory" {
		if len(parts) != 2 {
			return "", 0, "", fmt.Errorf("invalid directory snapshot")
		}
		return parts[0], uint32(mode), "", nil
	}
	if len(parts) != 3 || len(parts[2]) != 64 || strings.ToLower(parts[2]) != parts[2] {
		return "", 0, "", fmt.Errorf("invalid file snapshot hash")
	}
	if _, err := hex.DecodeString(parts[2]); err != nil {
		return "", 0, "", fmt.Errorf("invalid file snapshot hash")
	}
	return parts[0], uint32(mode), parts[2], nil
}
