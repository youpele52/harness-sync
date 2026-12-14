package plan

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

func findTargetRoot(roots []*os.Root, destination string) (*os.Root, string, bool, error) {
	var match *os.Root
	var relative string
	for _, root := range roots {
		rel, err := targetRelative(root.Name(), destination)
		if err == nil {
			if match != nil {
				return nil, "", false, fmt.Errorf("destination overlaps target roots: %s", destination)
			}
			match, relative = root, rel
			continue
		}
		alias, aliasErr := targetAlias(root.Name(), destination)
		if aliasErr != nil {
			return nil, "", false, aliasErr
		}
		if alias {
			return nil, "", false, fmt.Errorf("ambiguous destination alias: %s", destination)
		}
	}
	return match, relative, match != nil, nil
}

// targetAlias resolves parent aliases without dereferencing the destination
// leaf. A lexical/physical mismatch is rejected rather than guessed.
func targetAlias(root, destination string) (bool, error) {
	resolvedRoot, err := ResolvePath(root)
	if err != nil {
		return false, err
	}
	resolvedParent, err := ResolvePath(filepath.Dir(destination))
	if err != nil {
		return false, err
	}
	resolvedDestination := filepath.Join(resolvedParent, filepath.Base(destination))
	if runtime.GOOS == "darwin" || runtime.GOOS == "windows" {
		resolvedRoot, resolvedDestination = strings.ToLower(resolvedRoot), strings.ToLower(resolvedDestination)
	}
	_, err = targetRelative(resolvedRoot, resolvedDestination)
	return err == nil, nil
}

func targetPathKey(name string) string {
	if runtime.GOOS == "darwin" || runtime.GOOS == "windows" {
		return strings.ToLower(name)
	}
	return name
}

func targetRelative(root, destination string) (string, error) {
	if !filepath.IsAbs(root) || !filepath.IsAbs(destination) || filepath.Clean(root) != root || filepath.Clean(destination) != destination {
		return "", fmt.Errorf("target paths must be clean and absolute")
	}
	relative, err := filepath.Rel(root, destination)
	if err != nil || relative == "." || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("destination is outside target root: %s", destination)
	}
	return relative, nil
}
