//go:build windows

package securefs

import (
	"fmt"
	"os"
	"path/filepath"
)

// RootIdentity is a Windows identity candidate; native validation remains a
// release gate and identity is not proof of authorship or ownership.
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
	info, err := windowsFileInfo(file)
	if err != nil {
		return "", err
	}
	identity, err := windowsIdentity(info)
	if err != nil {
		return "", err
	}
	after, err := os.Lstat(root.Name())
	if err != nil || !after.IsDir() || !os.SameFile(opened, after) {
		return "", fmt.Errorf("root changed while inspecting")
	}
	return identity, nil
}
