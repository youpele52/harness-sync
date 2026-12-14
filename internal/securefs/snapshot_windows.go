//go:build windows

package securefs

import (
	"fmt"
	"os"

	"golang.org/x/sys/windows"
)

// SnapshotEntry is a Windows no-follow candidate; native verification remains
// required before relying on it for promotion or mutations.
type SnapshotEntry struct {
	parent  *PinnedParent
	file    *os.File
	initial windows.ByHandleFileInformation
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
	file, err := openLeafAt(parent.directories[len(parent.directories)-1], parent.leaf)
	if err != nil {
		return nil, err
	}
	info, err := windowsFileInfo(file)
	if err != nil || !validWindowsIdentity(info) || info.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 || (info.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY != 0) != directory {
		file.Close()
		return nil, fmt.Errorf("source entry is not an identifiable real file or directory")
	}
	if err := parent.Revalidate(); err != nil {
		file.Close()
		return nil, err
	}
	closeOnError = false
	return &SnapshotEntry{parent: parent, file: file, initial: info}, nil
}

func (s *SnapshotEntry) File() *os.File { return s.file }

func (s *SnapshotEntry) Identity() (string, error) {
	if s == nil || s.file == nil {
		return "", fmt.Errorf("source entry is closed")
	}
	if err := s.parent.Revalidate(); err != nil {
		return "", err
	}
	return windowsIdentity(s.initial)
}

func (s *SnapshotEntry) Finish() error {
	if s == nil || s.file == nil {
		return fmt.Errorf("source entry is closed")
	}
	current, err := windowsFileInfo(s.file)
	if err != nil || !sameWindowsContent(s.initial, current) {
		return fmt.Errorf("source changed while inspecting")
	}
	reopened, err := openLeafAt(s.parent.directories[len(s.parent.directories)-1], s.parent.leaf)
	if err != nil {
		return fmt.Errorf("source changed while inspecting: %w", err)
	}
	leaf, err := windowsFileInfo(reopened)
	reopened.Close()
	if err != nil || !sameWindowsContent(s.initial, leaf) {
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

// IdentityAfterRename reads the original handle, not the destination path.
// NTFS tunneling can restore an old name's creation time on rename. The
// volume and file index must remain stable while we hold this handle open.
func (s *SnapshotEntry) IdentityAfterRename() (string, error) {
	if err := s.parent.Revalidate(); err != nil {
		return "", err
	}
	now, err := windowsFileInfo(s.file)
	if err != nil {
		return "", err
	}
	if now.VolumeSerialNumber != s.initial.VolumeSerialNumber || now.FileIndexHigh != s.initial.FileIndexHigh || now.FileIndexLow != s.initial.FileIndexLow {
		return "", fmt.Errorf("staged file ID changed during publication")
	}
	return windowsIdentity(now)
}
