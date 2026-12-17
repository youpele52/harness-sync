//go:build windows

package state

import (
	"fmt"
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

// MutationLock is a Windows lock candidate; native Windows verification is a
// release gate. It is not connected to a live mutation command.
type MutationLock struct {
	file    *os.File
	overlap windows.Overlapped
}

func LockMutations(root *os.Root) (*MutationLock, error) {
	const name = "mutation.lock"
	directory, err := root.Open(".")
	if err != nil {
		return nil, fmt.Errorf("open pinned state directory: %w", err)
	}
	defer directory.Close()
	before, err := root.Lstat(name)
	create := false
	if os.IsNotExist(err) {
		create = true
	} else if err == nil {
		if !before.Mode().IsRegular() {
			return nil, fmt.Errorf("mutation lock must be a real file")
		}
	} else {
		return nil, err
	}
	file, err := openLockAt(directory, name, create)
	if err != nil {
		return nil, fmt.Errorf("open mutation lock: %w", err)
	}
	opened, err := file.Stat()
	if err != nil {
		file.Close()
		return nil, err
	}
	if !opened.Mode().IsRegular() || (before != nil && !os.SameFile(before, opened)) {
		file.Close()
		return nil, fmt.Errorf("mutation lock changed while opening")
	}
	lock := &MutationLock{file: file}
	if err := windows.LockFileEx(windows.Handle(file.Fd()), windows.LOCKFILE_FAIL_IMMEDIATELY|windows.LOCKFILE_EXCLUSIVE_LOCK, 0, 1, 0, &lock.overlap); err != nil {
		file.Close()
		return nil, fmt.Errorf("mutation lock unavailable: %w", err)
	}
	current, err := root.Lstat(name)
	if err != nil || !current.Mode().IsRegular() || !os.SameFile(opened, current) {
		lock.Close()
		return nil, fmt.Errorf("mutation lock changed after locking")
	}
	return lock, nil
}

func openLockAt(parent *os.File, name string, create bool) (*os.File, error) {
	unicodeName, err := windows.NewNTUnicodeString(name)
	if err != nil {
		return nil, err
	}
	attributes := windows.OBJECT_ATTRIBUTES{Length: uint32(unsafe.Sizeof(windows.OBJECT_ATTRIBUTES{})), RootDirectory: windows.Handle(parent.Fd()), ObjectName: unicodeName, Attributes: windows.OBJ_CASE_INSENSITIVE | windows.OBJ_DONT_REPARSE}
	disposition := uint32(windows.FILE_OPEN)
	if create {
		disposition = windows.FILE_CREATE
	}
	var handle windows.Handle
	var status windows.IO_STATUS_BLOCK
	err = windows.NtCreateFile(&handle, windows.FILE_GENERIC_READ|windows.FILE_GENERIC_WRITE, &attributes, &status, nil, 0, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, disposition, windows.FILE_NON_DIRECTORY_FILE|windows.FILE_OPEN_REPARSE_POINT|windows.FILE_SYNCHRONOUS_IO_NONALERT, 0, 0)
	if create && (err == windows.STATUS_OBJECT_NAME_COLLISION || err == windows.STATUS_OBJECT_NAME_EXISTS) {
		return nil, fmt.Errorf("%w: %w", os.ErrExist, err)
	}
	if err != nil {
		return nil, err
	}
	var info windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(handle, &info); err != nil {
		windows.CloseHandle(handle)
		return nil, err
	}
	if info.FileAttributes&(windows.FILE_ATTRIBUTE_REPARSE_POINT|windows.FILE_ATTRIBUTE_DIRECTORY) != 0 {
		windows.CloseHandle(handle)
		return nil, fmt.Errorf("mutation lock is a reparse point or directory")
	}
	file := os.NewFile(uintptr(handle), name)
	if file == nil {
		windows.CloseHandle(handle)
		return nil, fmt.Errorf("invalid mutation lock handle")
	}
	return file, nil
}

func (lock *MutationLock) Close() error {
	if lock == nil || lock.file == nil {
		return fmt.Errorf("mutation lock is already closed")
	}
	err := windows.UnlockFileEx(windows.Handle(lock.file.Fd()), 0, 1, 0, &lock.overlap)
	closeErr := lock.file.Close()
	lock.file = nil
	if err != nil {
		return fmt.Errorf("unlock mutation lock: %w", err)
	}
	return closeErr
}
