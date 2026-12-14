//go:build linux

package state

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"

	"golang.org/x/sys/unix"
)

func linkAnonymousJournalLinux(fileFD, directoryFD int, name string) error {
	err := unix.Linkat(fileFD, "", directoryFD, name, unix.AT_EMPTY_PATH)
	if err == nil || (!errors.Is(err, unix.EPERM) && !errors.Is(err, unix.ENOENT)) {
		return err
	}
	return linkAnonymousJournalViaProcLinux(fileFD, directoryFD, name)
}

// The procfs fallback is used only for the current process's still-open file
// descriptor, after checking the filesystem type. It never replaces a name.
func linkAnonymousJournalViaProcLinux(fileFD, directoryFD int, name string) error {
	proc, err := os.Open("/proc/self/fd")
	if err != nil {
		return fmt.Errorf("open proc descriptor directory: %w", err)
	}
	defer proc.Close()
	var info unix.Statfs_t
	if err := unix.Fstatfs(int(proc.Fd()), &info); err != nil {
		return err
	}
	if info.Type != unix.PROC_SUPER_MAGIC {
		return fmt.Errorf("descriptor directory is not procfs")
	}
	return unix.Linkat(int(proc.Fd()), strconv.Itoa(fileFD), directoryFD, name, unix.AT_SYMLINK_FOLLOW)
}

// publishAnonymousJournalFileLinux returns an open inode after no-replace
// publication and directory sync. On uncertain post-link failure it leaves
// the name intact for inspection, never deleting a potentially foreign object.
func publishAnonymousJournalFileLinux(root *os.Root, lock *MutationLock, name string, data []byte) (*os.File, error) {
	if name != "pending.json" && !validJournalDeltaName(name) {
		return nil, fmt.Errorf("invalid journal publication name")
	}
	directory, err := root.Open(".")
	if err != nil {
		return nil, err
	}
	defer directory.Close()
	fd, err := unix.Openat(int(directory.Fd()), ".", unix.O_TMPFILE|unix.O_RDWR|unix.O_CLOEXEC, 0600)
	if err != nil {
		return nil, fmt.Errorf("unnamed journal staging unavailable: %w", err)
	}
	file := os.NewFile(uintptr(fd), "anonymous-journal")
	if file == nil {
		unix.Close(fd)
		return nil, fmt.Errorf("invalid unnamed journal descriptor")
	}
	fail := func(err error) (*os.File, error) { file.Close(); return nil, err }
	if n, err := file.Write(data); err != nil || n != len(data) {
		if err == nil {
			err = io.ErrShortWrite
		}
		return fail(err)
	}
	if err := syncJournalFile(file); err != nil {
		return fail(fmt.Errorf("sync unnamed journal: %w", err))
	}
	if err := lock.Revalidate(root); err != nil {
		return fail(err)
	}
	if err := linkAnonymousJournalLinux(fd, int(directory.Fd()), name); err != nil {
		return fail(fmt.Errorf("atomic journal publication unavailable: %w", err))
	}
	if err := directory.Sync(); err != nil {
		return fail(fmt.Errorf("journal may exist; inspection required: %w", err))
	}
	return file, nil
}

// createAtomicInitialJournalLinux is a non-authorizing candidate. It is not
// connected to a CLI or production permit and has not been natively validated.
func createAtomicInitialJournalLinux(root *os.Root, lock *MutationLock, journal Journal) error {
	data, locked, err := initialJournalData(root, lock, journal)
	if err != nil {
		return err
	}
	file, err := publishAnonymousJournalFileLinux(root, lock, "pending.json", data)
	if err != nil {
		return err
	}
	defer file.Close()
	if err := verifyInitialJournal(root, lock, file, locked, data); err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("journal close failed; inspection required: %w", err)
	}
	return nil
}
