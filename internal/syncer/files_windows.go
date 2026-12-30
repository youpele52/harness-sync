package syncer

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"

	"golang.org/x/sys/windows"
	"harness-sync/internal/securefs"
)

func reparse(info os.FileInfo) bool {
	a, ok := info.Sys().(*syscall.Win32FileAttributeData)
	return !ok || a.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0
}

// Windows has no portable directory fsync. Files are flushed before moving.
func syncDir(string) error { return nil }
func moveExclusive(from, to string) error {
	a, err := windows.UTF16PtrFromString(from)
	if err != nil {
		return err
	}
	b, err := windows.UTF16PtrFromString(to)
	if err != nil {
		return err
	}
	return windows.MoveFileEx(a, b, windows.MOVEFILE_WRITE_THROUGH)
}

// Keep the stage open with delete sharing across MoveFileEx. Compare the
// destination to this handle's post-rename identity, including creation time.
func pinStage(path, identity string, dir bool) (func() (string, error), func(), error) {
	root, err := securefs.OpenRoot(filepath.Dir(path))
	if err != nil {
		return nil, nil, err
	}
	entry, err := securefs.OpenSnapshotEntry(root, filepath.Base(path), dir)
	if err != nil {
		root.Close()
		return nil, nil, err
	}
	closeStage := func() { entry.Close(); root.Close() }
	initial, err := entry.Identity()
	if err != nil || initial != identity {
		closeStage()
		return nil, nil, fmt.Errorf("staged object changed before publication")
	}
	return entry.IdentityAfterRename, closeStage, nil
}
