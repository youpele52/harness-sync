package syncer

import (
	"os"
	"syscall"

	"golang.org/x/sys/windows"
)

func reparse(info os.FileInfo) bool {
	a, ok := info.Sys().(*syscall.Win32FileAttributeData)
	return !ok || a.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0
}

// Windows has no portable directory fsync. Files are flushed before moving.
func syncDir(string) error { return nil }
func exclusive(from, to string) error {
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
