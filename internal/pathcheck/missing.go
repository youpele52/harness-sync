// Package pathcheck provides conservative read-only path checks.
package pathcheck

import (
	"fmt"
	"os"
	"path/filepath"
)

// MissingAncestor prevents treating a dangling or unreadable parent alias as
// evidence that a child path is simply absent.
func MissingAncestor(name string) error {
	current := filepath.Clean(name)
	for {
		info, err := os.Lstat(current)
		if err == nil {
			if info.Mode()&os.ModeSymlink != 0 {
				resolved, err := filepath.EvalSymlinks(current)
				if err != nil {
					return fmt.Errorf("parent alias cannot be resolved: %w", err)
				}
				info, err = os.Stat(resolved)
				if err != nil {
					return err
				}
			}
			if !info.IsDir() {
				return fmt.Errorf("ancestor must be a directory")
			}
			return nil
		}
		if !os.IsNotExist(err) {
			return err
		}
		parent := filepath.Dir(current)
		if parent == current {
			return fmt.Errorf("path has no accessible ancestor")
		}
		current = parent
	}
}
