//go:build darwin || linux

package bootstrap

import (
	"fmt"
	"os"

	"golang.org/x/sys/unix"
)

func checkPrivateDirectory(root *os.Root) error {
	directory, err := root.Open(".")
	if err != nil {
		return err
	}
	defer directory.Close()
	var info unix.Stat_t
	if err := unix.Fstat(int(directory.Fd()), &info); err != nil {
		return err
	}
	if info.Mode&unix.S_IFMT != unix.S_IFDIR || info.Uid != uint32(os.Geteuid()) || info.Mode&0077 != 0 {
		return fmt.Errorf("must be owned by this user with no group or other permissions")
	}
	return nil
}
