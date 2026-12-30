// Package plan provides read-only safety checks for prospective sync plans.
package plan

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// ResolvePath resolves existing symlink aliases and appends the unresolved
// suffix. Errors other than a missing component are not treated as absence.
// The result is a preflight observation, not a substitute for revalidation
// under a mutation lock or no-follow operations during apply.
func ResolvePath(name string) (string, error) {
	if name == "" {
		return "", fmt.Errorf("empty path")
	}
	absolute, err := filepath.Abs(name)
	if err != nil {
		return "", err
	}
	current := filepath.Clean(absolute)
	var suffix []string
	for {
		_, err = os.Lstat(current)
		if err == nil {
			resolved, err := filepath.EvalSymlinks(current)
			if err != nil {
				return "", fmt.Errorf("resolve %s: %w", current, err)
			}
			for i := len(suffix) - 1; i >= 0; i-- {
				resolved = filepath.Join(resolved, suffix[i])
			}
			return resolved, nil
		}
		if !os.IsNotExist(err) {
			return "", fmt.Errorf("inspect %s: %w", current, err)
		}
		parent := filepath.Dir(current)
		if parent == current {
			return "", fmt.Errorf("no existing ancestor for %s", name)
		}
		suffix = append(suffix, filepath.Base(current))
		current = parent
	}
}

// CheckOverlap checks a single source root against all destination roots.
func CheckOverlap(source string, destinations []string) error {
	return CheckOverlaps([]string{source}, destinations)
}

// ErrOverlap means that one folder is, or is inside, another.
var ErrOverlap = errors.New("overlapping paths")

// CheckOverlaps allows shared read-only sources but rejects equal or nested
// write roots and every source/write overlap. On macOS and Windows, case
// folding is intentionally conservative. Platform mount aliases still need
// separate verification; uncertain overlap must not authorize a write.
func CheckOverlaps(sources, destinations []string) error {
	if len(sources) == 0 {
		return fmt.Errorf("at least one source root is required")
	}
	paths := make([]string, 0, len(destinations)+len(sources))
	for _, name := range append(append([]string{}, sources...), destinations...) {
		resolved, err := ResolvePath(name)
		if err != nil {
			return err
		}
		if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
			resolved = strings.ToLower(resolved)
		}
		paths = append(paths, resolved)
	}
	for i := 0; i < len(paths); i++ {
		for j := i + 1; j < len(paths); j++ {
			if i < len(sources) && j < len(sources) {
				continue
			}
			if contains(paths[i], paths[j]) || contains(paths[j], paths[i]) {
				return fmt.Errorf("%w: %s and %s", ErrOverlap, paths[i], paths[j])
			}
		}
	}
	return nil
}

func contains(parent, child string) bool {
	rel, err := filepath.Rel(parent, child)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
