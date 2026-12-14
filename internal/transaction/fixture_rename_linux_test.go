//go:build linux

package transaction

import (
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

func fixtureRenameNoReplace(source, destination string) error {
	directory, err := os.Open(filepath.Dir(source))
	if err != nil {
		return err
	}
	defer directory.Close()
	return unix.Renameat2(int(directory.Fd()), filepath.Base(source), int(directory.Fd()), filepath.Base(destination), unix.RENAME_NOREPLACE)
}
