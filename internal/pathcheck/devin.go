package pathcheck

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// RejectLegacyDevinRoot fails closed for known legacy Windsurf/Cascade path
// components, including existing parent aliases. It is not proof that another
// path belongs to current Devin Desktop or that Devin Local is active.
func RejectLegacyDevinRoot(name string) error {
	if !filepath.IsAbs(name) {
		return fmt.Errorf("Devin root must be absolute")
	}
	if legacyComponents(name) {
		return fmt.Errorf("legacy Windsurf/Cascade roots are excluded")
	}
	current := filepath.Clean(name)
	for {
		_, err := os.Lstat(current)
		if err == nil {
			resolved, err := filepath.EvalSymlinks(current)
			if err != nil {
				return fmt.Errorf("Devin root alias cannot be resolved: %w", err)
			}
			if legacyComponents(resolved) {
				return fmt.Errorf("legacy Windsurf/Cascade roots are excluded")
			}
			return nil
		}
		if !os.IsNotExist(err) {
			return err
		}
		parent := filepath.Dir(current)
		if parent == current {
			return fmt.Errorf("Devin root has no accessible ancestor")
		}
		current = parent
	}
}

func legacyComponents(name string) bool {
	for component := range strings.SplitSeq(filepath.ToSlash(filepath.Clean(name)), "/") {
		switch strings.ToLower(component) {
		case "windsurf", ".windsurf", "codeium", ".codeium", "cascade", ".cascade":
			return true
		}
	}
	return false
}
