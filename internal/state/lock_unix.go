//go:build darwin || linux

package state

import (
	"fmt"
	"os"

	"golang.org/x/sys/unix"
)

// MutationLock serializes cooperating mutations through a stable lock file in
// an already-open tool-state root. It is not wired to a live write command.
// Directory trust, destination preflight and revalidation remain mandatory.
type MutationLock struct{ file *os.File }

func LockMutations(root *os.Root) (*MutationLock, error) {
	const name = "mutation.lock"
	directory, err := root.Open(".")
	if err != nil {
		return nil, fmt.Errorf("open pinned state directory: %w", err)
	}
	defer directory.Close()
	before, err := root.Lstat(name)
	flags := unix.O_RDWR | unix.O_CLOEXEC | unix.O_NOFOLLOW
	if os.IsNotExist(err) {
		flags |= unix.O_CREAT | unix.O_EXCL
	} else if err == nil {
		if !before.Mode().IsRegular() {
			return nil, fmt.Errorf("mutation lock must be a real file")
		}
	} else {
		return nil, err
	}
	fd, err := unix.Openat(int(directory.Fd()), name, flags, 0600)
	if err != nil {
		return nil, fmt.Errorf("open mutation lock: %w", err)
	}
	file := os.NewFile(uintptr(fd), name)
	if file == nil {
		unix.Close(fd)
		return nil, fmt.Errorf("open mutation lock returned invalid descriptor")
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
	if err := unix.Flock(int(file.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		file.Close()
		return nil, fmt.Errorf("mutation lock unavailable: %w", err)
	}
	current, err := root.Lstat(name)
	if err != nil || !current.Mode().IsRegular() || !os.SameFile(opened, current) {
		unix.Flock(int(file.Fd()), unix.LOCK_UN)
		file.Close()
		return nil, fmt.Errorf("mutation lock changed after locking")
	}
	return &MutationLock{file: file}, nil
}

func (lock *MutationLock) Close() error {
	if lock == nil || lock.file == nil {
		return fmt.Errorf("mutation lock is already closed")
	}
	err := unix.Flock(int(lock.file.Fd()), unix.LOCK_UN)
	closeErr := lock.file.Close()
	lock.file = nil
	if err != nil {
		return err
	}
	return closeErr
}
