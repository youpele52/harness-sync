//go:build darwin || linux

package securefs

import (
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

// RootIdentity observes a pinned directory identity without claiming source
// authorship or ownership. Callers must revalidate it under the mutation lock.
func RootIdentity(root *os.Root) (string, error) {
	if root == nil || !filepath.IsAbs(root.Name()) {
		return "", fmt.Errorf("absolute root is required")
	}
	before, err := os.Lstat(root.Name())
	if err != nil || !before.IsDir() {
		return "", fmt.Errorf("root path is not a real directory")
	}
	file, err := root.Open(".")
	if err != nil {
		return "", err
	}
	defer file.Close()
	opened, err := file.Stat()
	if err != nil || !os.SameFile(before, opened) {
		return "", fmt.Errorf("root changed while opening")
	}
	var info unix.Stat_t
	if err := unix.Fstat(int(file.Fd()), &info); err != nil {
		return "", err
	}
	identity, err := stableUnixIdentity(int(file.Fd()), ".", info)
	if err != nil {
		return "", err
	}
	after, err := os.Lstat(root.Name())
	if err != nil || !after.IsDir() || !os.SameFile(opened, after) {
		return "", fmt.Errorf("root changed while inspecting")
	}
	return identity, nil
}
