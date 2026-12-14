//go:build darwin || linux

package securefs

import (
	"fmt"
	"os"

	"golang.org/x/sys/unix"
)

// SnapshotEntry pins a no-follow leaf and its parent chain during observation.
// It is not an atomic source snapshot or authorization to write.
type SnapshotEntry struct {
	parent  *PinnedParent
	file    *os.File
	initial unix.Stat_t
}

func OpenSnapshotEntry(root *os.Root, relative string, directory bool) (*SnapshotEntry, error) {
	parent, err := OpenParentNoFollow(root, relative)
	if err != nil {
		return nil, err
	}
	closeOnError := true
	defer func() {
		if closeOnError {
			parent.Close()
		}
	}()
	fd := int(parent.directories[len(parent.directories)-1].Fd())
	var before unix.Stat_t
	if err := unix.Fstatat(fd, parent.leaf, &before, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		return nil, err
	}
	kind := uint32(unix.S_IFREG)
	if directory {
		kind = unix.S_IFDIR
	}
	if uint32(before.Mode)&unix.S_IFMT != kind {
		return nil, fmt.Errorf("source entry must be a real %s", snapshotKind(directory))
	}
	flags := unix.O_RDONLY | unix.O_CLOEXEC | unix.O_NOFOLLOW | unix.O_NONBLOCK
	if directory {
		flags |= unix.O_DIRECTORY
	}
	child, err := unix.Openat(fd, parent.leaf, flags, 0)
	if err != nil {
		return nil, err
	}
	file := os.NewFile(uintptr(child), parent.leaf)
	if file == nil {
		unix.Close(child)
		return nil, fmt.Errorf("invalid source descriptor")
	}
	var opened unix.Stat_t
	if err := unix.Fstat(child, &opened); err != nil || !sameUnixObject(before, opened) {
		file.Close()
		return nil, fmt.Errorf("source changed while opening")
	}
	if err := parent.Revalidate(); err != nil {
		file.Close()
		return nil, err
	}
	closeOnError = false
	return &SnapshotEntry{parent: parent, file: file, initial: opened}, nil
}

func (s *SnapshotEntry) File() *os.File { return s.file }

func (s *SnapshotEntry) Identity() (string, error) {
	if s == nil || s.file == nil {
		return "", fmt.Errorf("source entry is closed")
	}
	if err := s.parent.Revalidate(); err != nil {
		return "", err
	}
	parentFD := int(s.parent.directories[len(s.parent.directories)-1].Fd())
	return stableUnixIdentity(parentFD, s.parent.leaf, s.initial)
}

func (s *SnapshotEntry) Finish() error {
	if s == nil || s.file == nil {
		return fmt.Errorf("source entry is closed")
	}
	var handle, leaf unix.Stat_t
	parentFD := int(s.parent.directories[len(s.parent.directories)-1].Fd())
	if err := unix.Fstat(int(s.file.Fd()), &handle); err != nil {
		return err
	}
	if err := unix.Fstatat(parentFD, s.parent.leaf, &leaf, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		return err
	}
	if !sameUnixObject(s.initial, handle) || !sameUnixObject(s.initial, leaf) {
		return fmt.Errorf("source entry changed while inspecting")
	}
	return s.parent.Revalidate()
}

func (s *SnapshotEntry) Close() error {
	if s == nil || s.file == nil {
		return fmt.Errorf("source entry is closed")
	}
	err := s.file.Close()
	s.file = nil
	if parentErr := s.parent.Close(); err == nil {
		err = parentErr
	}
	return err
}

func snapshotKind(directory bool) string {
	if directory {
		return "directory"
	}
	return "regular file"
}
