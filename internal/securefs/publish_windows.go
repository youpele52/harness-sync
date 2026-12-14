//go:build windows

package securefs

import (
	"crypto/sha256"
	"fmt"
	"io"
	"unsafe"

	"golang.org/x/sys/windows"
)

type windowsFileLinkInformation struct {
	ReplaceIfExists byte
	RootDirectory   windows.Handle
	FileNameLength  uint32
	FileName        [windows.MAX_PATH]uint16
}

// PublishNewFile is a Windows candidate. It links the staged handle to an
// absent destination without replacement; no production permit constructor
// exists and native durability and restricted-user tests are required.
func (s *StagedFile) PublishNewFile(permit *PublicationPermit) error {
	if s == nil || s.file == nil || s.parent == nil || permit == nil || !permit.journalDurable {
		return fmt.Errorf("durable publication evidence is unavailable")
	}
	p := s.parent
	if permit.transaction != s.transaction || permit.planID != s.planID || permit.destination != p.destination || permit.stageName != s.name || permit.identity != s.identity || permit.contentSHA256 != s.digest {
		return fmt.Errorf("publication permit does not match staged object")
	}
	if err := s.verifyStage(); err != nil {
		return err
	}
	directory := p.directories[len(p.directories)-1]
	name, err := windows.UTF16FromString(p.leaf)
	if err != nil {
		return err
	}
	var link windowsFileLinkInformation
	if len(name) > len(link.FileName) {
		return fmt.Errorf("destination name is too long")
	}
	link.RootDirectory = windows.Handle(directory.Fd())
	link.FileNameLength = uint32((len(name) - 1) * 2)
	copy(link.FileName[:], name)
	var status windows.IO_STATUS_BLOCK
	const fileLinkInformation = 11
	if err := windows.NtSetInformationFile(windows.Handle(s.file.Fd()), &status, (*byte)(unsafe.Pointer(&link)), uint32(unsafe.Sizeof(link)), fileLinkInformation); err != nil {
		return fmt.Errorf("publish absent destination: %w", err)
	}
	if err := s.verifyPublished(); err != nil {
		return fmt.Errorf("destination may exist; journal recovery required: %w", err)
	}
	if err := windows.FlushFileBuffers(windows.Handle(directory.Fd())); err != nil {
		return fmt.Errorf("destination may exist; directory flush unavailable: %w", err)
	}
	if err := s.verifyPublished(); err != nil {
		return fmt.Errorf("destination may exist; journal recovery required: %w", err)
	}
	if err := p.Revalidate(); err != nil {
		return fmt.Errorf("destination may exist; journal recovery required: %w", err)
	}
	return nil
}

func (s *StagedFile) verifyStage() error {
	p := s.parent
	if err := p.Revalidate(); err != nil {
		return err
	}
	directory := p.directories[len(p.directories)-1]
	before, err := windowsFileInfo(s.file)
	if err != nil {
		return err
	}
	identity, err := windowsIdentity(before)
	if err != nil || identity != s.identity || before.FileAttributes&(windows.FILE_ATTRIBUTE_REPARSE_POINT|windows.FILE_ATTRIBUTE_DIRECTORY) != 0 {
		return fmt.Errorf("staged identity changed")
	}
	if err := checkWindowsStateACL(s.file); err != nil {
		return err
	}
	reopened, err := openLeafAt(directory, s.name)
	if err != nil {
		return err
	}
	named, namedErr := windowsFileInfo(reopened)
	reopened.Close()
	if namedErr != nil || !sameWindowsContent(before, named) {
		return fmt.Errorf("staged path changed")
	}
	if _, err := s.file.Seek(0, io.SeekStart); err != nil {
		return err
	}
	hash := sha256.New()
	if _, err := io.Copy(hash, s.file); err != nil {
		return err
	}
	after, err := windowsFileInfo(s.file)
	if err != nil || !sameWindowsContent(before, after) || fmt.Sprintf("%x", hash.Sum(nil)) != s.digest {
		return fmt.Errorf("staged content changed")
	}
	return p.Revalidate()
}

func (s *StagedFile) verifyPublished() error {
	p := s.parent
	directory := p.directories[len(p.directories)-1]
	file, err := openLeafAt(directory, p.leaf)
	if err != nil {
		return err
	}
	info, infoErr := windowsFileInfo(file)
	file.Close()
	if infoErr != nil || info.FileAttributes&(windows.FILE_ATTRIBUTE_REPARSE_POINT|windows.FILE_ATTRIBUTE_DIRECTORY) != 0 {
		return fmt.Errorf("published destination is not a regular file")
	}
	identity, err := windowsIdentity(info)
	if err != nil || identity != s.identity {
		return fmt.Errorf("published identity differs from staged evidence")
	}
	return s.verifyStage()
}
