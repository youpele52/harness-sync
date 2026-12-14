//go:build windows

package bootstrap

import (
	"os"

	"harness-sync/internal/securefs"
)

func checkPrivateDirectory(root *os.Root) error {
	return securefs.CheckStateRoot(root)
}
