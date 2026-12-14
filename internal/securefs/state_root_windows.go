//go:build windows

package securefs

import (
	"fmt"
	"os"
)

// CheckStateRoot validates a conservative Windows owner/DACL policy. Native
// Windows tests and ancestor trust checks remain mandatory before apply.
func CheckStateRoot(root *os.Root) error {
	if root == nil {
		return fmt.Errorf("state root is required")
	}
	dir, err := root.Open(".")
	if err != nil {
		return err
	}
	defer dir.Close()
	info, err := dir.Stat()
	if err != nil || !info.IsDir() {
		return fmt.Errorf("state root is not a directory")
	}
	return checkWindowsStateACL(dir)
}
